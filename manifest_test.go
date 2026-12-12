package main

import (
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
)

func testSteamBlob(tag byte, b []byte) []byte {
	return append(binary.AppendUvarint([]byte{tag}, uint64(len(b))), b...)
}

func testMapping(name string, flags byte, content string) []byte {
	digest := sha1.Sum([]byte(content))
	file := testSteamBlob(10, []byte(name))
	file = append(file, 16, byte(len(content)), 24, flags)
	file = append(file, testSteamBlob(42, digest[:])...)
	return testSteamBlob(10, file)
}

func testSteamCache(encrypted bool, payload []byte) []byte {
	return testSteamCacheIDs(encrypted, payload, 1, 2)
}

func testSteamCacheIDs(encrypted bool, payload []byte, depot, manifest uint64) []byte {
	data := binary.LittleEndian.AppendUint32(nil, 0x71F617D0)
	data = binary.LittleEndian.AppendUint32(data, uint32(len(payload)))
	data = append(data, payload...)
	meta := binary.AppendUvarint([]byte{8}, depot)
	meta = binary.AppendUvarint(append(meta, 16), manifest)
	if encrypted {
		meta = append(meta, 32, 1, 64)
	} else {
		meta = append(meta, 32, 0, 72)
	}
	meta = binary.AppendUvarint(meta, uint64(crc32.ChecksumIEEE(data[4:])))
	data = binary.LittleEndian.AppendUint32(data, 0x1F4812BE)
	data = binary.LittleEndian.AppendUint32(data, uint32(len(meta)))
	data = append(data, meta...)
	data = binary.LittleEndian.AppendUint32(data, 0x1B81B817)
	data = binary.LittleEndian.AppendUint32(data, 0)
	return binary.LittleEndian.AppendUint32(data, 0x32C415AB)
}

func TestSwitchWithCachedManifest(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		g, src, receipt := switchFixture(t)
		var payload []byte
		for _, path := range []string{launcher, shipping, pack} {
			payload = append(payload, testMapping(path, 0, "previous")...)
		}
		putFile(t, filepath.Join(g.steam, "depotcache", manifestName), string(testSteamCacheIDs(encrypted, payload, depotID, phaseManifest)))
		putFile(t, filepath.Join(src, launcher), "altered!")
		if err := g.change(ready, src, receipt, quietProgress); err == nil {
			t.Fatal("receipt overrode a manifest hash mismatch")
		}
		requireFile(t, filepath.Join(g.live, launcher), "installed")
		putFile(t, filepath.Join(src, launcher), "previous")
		if err := g.change(ready, src, "", quietProgress); err != nil {
			t.Fatal(err)
		}
		requireState(t, g, phaseActive)
	}
}

func TestSteamCache(t *testing.T) {
	payload := append(testMapping("game", 64, ""), testMapping("game\\test.bin", 0, "test")...)
	for _, encrypted := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "fixture.manifest")
		if err := os.WriteFile(path, testSteamCache(encrypted, payload), 0600); err != nil {
			t.Fatal(err)
		}
		files, err := readManifest(path, 1, 2)
		name := "game/test.bin"
		if encrypted {
			name = ""
			if !errors.Is(err, errEncryptedManifest) {
				t.Fatal("missing encrypted-name warning", err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		want := manifestFile{name, 4, sha1.Sum([]byte("test"))}
		if len(files) != 1 || files[0] != want {
			t.Fatalf("got %v; wanted %v", files, want)
		}
	}
}

func TestRejectBadSteamCache(t *testing.T) {
	payload := testMapping("hello", 0, "test")
	good := testSteamCache(false, payload)
	for i := 0; i < len(good); i++ {
		if _, err := decodeSteamManifest(good[:i], 1, 2); err == nil {
			t.Fatalf("accepted truncation to %d bytes", i)
		}
	}
	if _, err := decodeSteamManifest(good, 1, 3); err == nil {
		t.Fatal("accepted a different manifest ID")
	}
	if _, err := decodeSteamManifest(good, 3, 2); err == nil {
		t.Fatal("accepted a different depot ID")
	}
	good[13] ^= 1
	if _, err := decodeSteamManifest(good, 1, 2); err == nil {
		t.Fatal("accepted bad CRC")
	}
	for _, invalid := range [][]byte{
		{10, 255}, {10, 3, 10, 20, 0}, {10, 4, 10, 2, 'A', 'B'},
		testMapping("..\\escape", 0, "test"),
		testMapping("C:/windows", 0, "test"),
		testMapping("foo/./bar", 0, "test"),
		testMapping("foo:bar", 0, "test"),
		append(payload, testMapping("HELLO", 0, "another")...),
	} {
		if _, err := decodeSteamManifest(testSteamCache(false, invalid), 1, 2); err == nil {
			t.Fatalf("accepted bad payload: %x", invalid)
		}
	}
}
