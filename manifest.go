package main

import (
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type manifestFile struct {
	Name string
	Size int64
	SHA1 [20]byte
}

// A Steam cache may have encrypted names but usable per-file hashes.
var errEncryptedManifest = errors.New("Steam cached encrypted file names")
var errManifestFormat = errors.New("invalid or incomplete Steam depot manifest")

// Parse the Steam client's cached ContentManifest, without a Steam login or
// decryption keys. The local CRC catches corruption; it is not a signature.
func readManifest(path string, depot, manifest uint64) ([]manifestFile, error) {
	const limit = 32 << 20
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errManifestFormat
	}
	return decodeSteamManifest(data, depot, manifest)
}

func decodeSteamManifest(data []byte, depot, manifest uint64) ([]manifestFile, error) {
	rest := data
	var sections [3][]byte
	for i, magic := range []uint32{0x71F617D0, 0x1F4812BE, 0x1B81B817} {
		if len(rest) < 8 || binary.LittleEndian.Uint32(rest) != magic {
			return nil, errManifestFormat
		}
		n := binary.LittleEndian.Uint32(rest[4:])
		rest = rest[8:]
		if uint64(n) > uint64(len(rest)) {
			return nil, errManifestFormat
		}
		sections[i], rest = rest[:n], rest[n:]
	}
	if len(rest) != 4 || binary.LittleEndian.Uint32(rest) != 0x32C415AB {
		return nil, errManifestFormat
	}

	// ContentManifestMetadata fields 1 and 2 are IDs, 4 is filename
	// encryption, 5 is original size, 8 and 9 are encrypted and clear CRCs.
	payload, metadata := sections[0], sections[1]
	var meta [10]uint64
	for len(metadata) > 0 {
		field, err := nextSteamField(&metadata)
		if err != nil {
			return nil, err
		}
		if field.number < uint64(len(meta)) {
			meta[field.number] = field.value
		}
	}
	if depot == 0 || manifest == 0 || meta[1] != depot || meta[2] != manifest {
		return nil, fmt.Errorf("Steam cache does not match depot %d, manifest %d", depot, manifest)
	}
	encrypted := meta[4] != 0
	crc := meta[9]
	if encrypted {
		crc = meta[8]
	}
	if crc != 0 && uint64(crc32.ChecksumIEEE(data[4:8+len(payload)])) != crc {
		return nil, errManifestFormat
	}

	var files []manifestFile
	var total int64
	seen := make(map[string]bool)
	for len(payload) > 0 {
		field, err := nextSteamField(&payload)
		if err != nil || field.number != 1 || len(field.data) == 0 {
			return nil, errManifestFormat
		}
		file, directory, err := steamMapping(field.data, encrypted)
		if err != nil {
			return nil, err
		}
		if directory {
			continue
		}
		if !encrypted {
			key := strings.ToLower(file.Name)
			if seen[key] {
				return nil, fmt.Errorf("duplicate Steam file %q", file.Name)
			}
			seen[key] = true
		}
		if file.Size > math.MaxInt64-total || len(files) >= 100000 {
			return nil, errManifestFormat
		}
		total += file.Size
		files = append(files, file)
	}
	if len(files) == 0 || (meta[5] != 0 && meta[5] != uint64(total)) {
		return nil, errManifestFormat
	}
	if encrypted {
		return files, errEncryptedManifest
	}
	return files, nil
}

func steamMapping(data []byte, encrypted bool) (manifestFile, bool, error) {
	var file manifestFile
	var rawName, digest []byte
	var flags uint64
	for len(data) > 0 {
		field, err := nextSteamField(&data)
		if err != nil {
			return file, false, err
		}
		switch field.number {
		case 1:
			rawName = field.data
		case 2:
			file.Size = int64(field.value)
		case 3:
			flags = field.value
		case 5:
			digest = field.data
		case 7:
			if len(field.data) != 0 {
				return file, false, errors.New("links are unsupported in the Windows depot")
			}
		}
	}
	if len(rawName) == 0 || file.Size < 0 || flags&512 != 0 {
		return file, false, errManifestFormat
	}
	if flags&64 != 0 {
		return file, true, nil
	}
	if !encrypted {
		file.Name = strings.ReplaceAll(string(rawName), "\\", "/")
		if !fs.ValidPath(file.Name) || file.Name == "." || !filepath.IsLocal(file.Name) ||
			strings.ContainsAny(file.Name, "<>:\"|?*\x00") {
			return file, false, fmt.Errorf("unsafe Steam file name %q", file.Name)
		}
		for _, part := range strings.Split(file.Name, "/") {
			if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
				return file, false, errManifestFormat
			}
		}
	}
	if len(digest) != sha1.Size {
		return file, false, errManifestFormat
	}
	copy(file.SHA1[:], digest)
	if file.SHA1 == [20]byte{} {
		if file.Size > 0 {
			return file, false, errManifestFormat
		}
		// Steam sometimes stores twenty zero bytes for an empty file.
		file.SHA1 = sha1.Sum(nil)
	}
	return file, false, nil
}

type steamField struct {
	number uint64
	value  uint64
	data   []byte
}

// FileMapping and ContentManifestMetadata use only varints and byte strings.
// Nested chunk metadata is a length-delimited blob and can be skipped whole.
func nextSteamField(data *[]byte) (steamField, error) {
	tag, n := binary.Uvarint(*data)
	if n <= 0 || tag>>3 == 0 || tag>>3 > (1<<29)-1 {
		return steamField{}, errManifestFormat
	}
	field := steamField{number: tag >> 3}
	rest := (*data)[n:]
	value, n := binary.Uvarint(rest)
	if n <= 0 {
		return field, errManifestFormat
	}
	rest = rest[n:]
	switch tag & 7 {
	case 0:
		field.value = value
	case 2:
		if value > uint64(len(rest)) {
			return field, errManifestFormat
		}
		field.data, rest = rest[:value], rest[value:]
	default:
		return field, errManifestFormat
	}
	*data = rest
	return field, nil
}
