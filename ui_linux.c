// go:build linux && cgo

#include "ui_linux.h"
#include <math.h>
#include <string.h>

/* All GTK calls run on the locked main thread. Signals only queue action
 * numbers. Go owns the application state and never leaves pointers in GTK. */
static GtkWidget *main_win, *editor_win, *win, *sheet, *container, *footer,
    *combo, *entry, *text_view, *progress, *progress_label;
static GdkPixbuf *logo;
static int pending, combo_id;
static GtkWidget *field_dialog, *field_box, *field_value;
static GPtrArray *values;
static void emit(GtkWidget *widget, gpointer data) {
  if (!pending)
    pending = GPOINTER_TO_INT(data);
}
static gboolean close_win(GtkWidget *w, GdkEvent *event, gpointer data) {
  emit(w, GINT_TO_POINTER(1));
  return TRUE;
}
static gboolean key_press(GtkWidget *w, GdkEventKey *event, gpointer data) {
  if (event->keyval == GDK_KEY_Escape) {
    emit(w, GINT_TO_POINTER(2));
    return TRUE;
  }
  return FALSE;
}
static void style(GtkWidget *w, const char *css) {
  if (css && *css)
    gtk_style_context_add_class(gtk_widget_get_style_context(w), css);
}
static GtkWidget *label(const char *text, const char *css) {
  GtkWidget *w = gtk_label_new(text);
  gtk_label_set_xalign(GTK_LABEL(w), 0);
  style(w, css);
  return w;
}
static void add(GtkWidget *parent, GtkWidget *child, int expand) {
  gtk_box_pack_start(GTK_BOX(parent), child, expand, TRUE, 0);
}
static GtkWidget *box(int vertical, int spacing) {
  return gtk_box_new(vertical ? GTK_ORIENTATION_VERTICAL
                              : GTK_ORIENTATION_HORIZONTAL,
                     spacing);
}
static GtkWidget *window(const char *title) {
  GtkWidget *w = gtk_window_new(GTK_WINDOW_TOPLEVEL);
  gtk_window_set_title(GTK_WINDOW(w), title);
  gtk_window_set_default_size(GTK_WINDOW(w), 820, 592);
  gtk_window_set_position(GTK_WINDOW(w), GTK_WIN_POS_CENTER);
  gtk_window_set_icon(GTK_WINDOW(w), logo);
  g_signal_connect(w, "delete-event", G_CALLBACK(close_win), NULL);
  g_signal_connect(w, "key-press-event", G_CALLBACK(key_press), NULL);
  return w;
}
int start_ui(const void *icon, size_t length, const char *theme) {
  g_set_prgname("p2rt");
  g_set_application_name("P2RT");
  if (!gtk_init_check(NULL, NULL))
    return 0;
  GtkSettings *settings = gtk_settings_get_default();
  g_object_set(settings, "gtk-application-prefer-dark-theme", TRUE, NULL);
  GtkCssProvider *css = gtk_css_provider_new();
  GError *err = NULL;
  if (!gtk_css_provider_load_from_data(css, theme, -1, &err)) {
    g_printerr("%s\n", err->message);
    g_clear_error(&err);
  }
  gtk_style_context_add_provider_for_screen(
      gdk_screen_get_default(), GTK_STYLE_PROVIDER(css),
      GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
  g_object_unref(css);
  GdkPixbufLoader *loader = gdk_pixbuf_loader_new_with_type("png", NULL);
  if (loader) {
    if (gdk_pixbuf_loader_write(loader, icon, length, NULL) &&
        gdk_pixbuf_loader_close(loader, NULL)) {
      logo = gdk_pixbuf_loader_get_pixbuf(loader);
      if (logo)
        g_object_ref(logo);
    }
    g_object_unref(loader);
  }
  main_win = win = window("P2RT  •  Phase 2 Rollback Tool");
  return 1;
}
static gboolean stripes(GtkWidget *widget, cairo_t *cr, gpointer data) {
  int w = gtk_widget_get_allocated_width(widget);
  cairo_set_source_rgb(cr, .03, .07, .11);
  cairo_paint(cr);
  cairo_set_source_rgb(cr, 1, .81, .28);
  for (int x = -20; x < w; x += 20) {
    cairo_move_to(cr, x, 8);
    cairo_rel_line_to(cr, 8, -8);
    cairo_rel_line_to(cr, 10, 0);
    cairo_rel_line_to(cr, -8, 8);
    cairo_close_path(cr);
  }
  cairo_fill(cr);
  return TRUE;
}
static const double accent[][3] = {
    {1, .81, .28}, {.33, .86, .91}, {1, .43, .39}};
static gboolean glyph(GtkWidget *widget, cairo_t *cr, gpointer data) {
  int kind = GPOINTER_TO_INT(data);
  const double *color = accent[kind];
  cairo_translate(cr, 0, (gtk_widget_get_allocated_height(widget) - 62) / 2.);
  cairo_set_source_rgb(cr, color[0], color[1], color[2]);
  cairo_arc(cr, 52, 10, 10, -G_PI / 2, 0);
  cairo_arc(cr, 52, 52, 10, 0, G_PI / 2);
  cairo_arc(cr, 10, 52, 10, G_PI / 2, G_PI);
  cairo_arc(cr, 10, 10, 10, G_PI, 1.5 * G_PI);
  cairo_fill(cr);
  cairo_set_source_rgb(cr, .04, .09, .14);
  if (kind == 0) {
    for (int i = 0; i < 2; i++) {
      cairo_move_to(cr, 11 + 19 * i, 31);
      cairo_rel_line_to(cr, 18, -16);
      cairo_rel_line_to(cr, 0, 32);
      cairo_close_path(cr);
      cairo_fill(cr);
    }
  } else if (kind == 1) {
    cairo_rectangle(cr, 12, 14, 38, 8);
    cairo_rectangle(cr, 15, 25, 32, 21);
    cairo_fill(cr);
    cairo_set_source_rgb(cr, color[0], color[1], color[2]);
    cairo_rectangle(cr, 25, 29, 12, 4);
    cairo_fill(cr);
  } else {
    cairo_set_line_width(cr, 3);
    for (int i = 0; i < 3; i++) {
      int x = i == 1 ? 40 : 22 + i * 2, y = 19 + 12 * i;
      cairo_move_to(cr, 13, y);
      cairo_line_to(cr, x - 5, y);
      cairo_move_to(cr, x + 5, y);
      cairo_line_to(cr, 49, y);
      cairo_stroke(cr);
      cairo_arc(cr, x, y, 4.5, 0, 2 * G_PI);
      cairo_stroke(cr);
    }
  }
  return TRUE;
}
void new_page(const char *section, const char *status, int editor) {
  pending = 0;
  if (editor && !editor_win) {
    editor_win = window("P2RT  •  Project Playtime Editor");
    // Fit a full Unreal input binding on a standard 1280 x 800 Deck screen.
    gtk_window_set_default_size(GTK_WINDOW(editor_win), 1000, 592);
    gtk_window_set_transient_for(GTK_WINDOW(editor_win), GTK_WINDOW(main_win));
    gtk_window_set_modal(GTK_WINDOW(editor_win), TRUE);
    gtk_window_set_position(GTK_WINDOW(editor_win),
                            GTK_WIN_POS_CENTER_ON_PARENT);
  }
  if (!editor && editor_win) {
    gtk_widget_destroy(editor_win);
    editor_win = NULL;
  }
  win = editor ? editor_win : main_win;
  GtkWidget *old = gtk_bin_get_child(GTK_BIN(win));
  if (old)
    gtk_widget_destroy(old);
  GtkWidget *page = box(1, 0);
  gtk_container_add(GTK_CONTAINER(win), page);
  GtkWidget *banner = box(0, 16);
  style(banner, "banner");
  add(page, banner, 0);
  if (logo) {
    GdkPixbuf *scaled =
        gdk_pixbuf_scale_simple(logo, 66, 66, GDK_INTERP_BILINEAR);
    add(banner, gtk_image_new_from_pixbuf(scaled), 0);
    g_object_unref(scaled);
  }
  GtkWidget *titles = box(1, 3);
  add(banner, titles, 1);
  gtk_widget_set_valign(titles, GTK_ALIGN_CENTER);
  add(titles, label("MPGA    /    MAKE PROJECT GREAT AGAIN", "kicker"), 0);
  add(titles,
      label(editor ? "PROJECT PLAYTIME EDITOR" : "PHASE 2 ROLLBACK TOOL",
            "title"),
      0);
  GtkWidget *chip = label("LINUX   /   STEAM DECK", "tag");
  gtk_widget_set_valign(chip, GTK_ALIGN_CENTER);
  add(banner, chip, 0);
  GtkWidget *border = gtk_drawing_area_new();
  gtk_widget_set_size_request(border, -1, 8);
  g_signal_connect(border, "draw", G_CALLBACK(stripes), NULL);
  add(page, border, 0);
  GtkWidget *scroll = gtk_scrolled_window_new(NULL, NULL);
  gtk_scrolled_window_set_policy(GTK_SCROLLED_WINDOW(scroll), GTK_POLICY_NEVER,
                                 GTK_POLICY_AUTOMATIC);
  gtk_scrolled_window_set_min_content_height(GTK_SCROLLED_WINDOW(scroll), 240);
  add(page, scroll, 1);
  sheet = container = box(1, 12);
  style(sheet, "sheet");
  gtk_container_add(GTK_CONTAINER(scroll), sheet);
  row();
  add(container, label(section, "category"), 1);
  add(container, label(status, "signal"), 0);
  end_row();
  GtkWidget *bar = box(0, 0);
  style(bar, "status");
  add(page, bar, 0);
  footer = label("", "");
  gtk_label_set_line_wrap(GTK_LABEL(footer), TRUE);
  gtk_label_set_max_width_chars(GTK_LABEL(footer), 65);
  add(bar, footer, 1);
  combo = entry = text_view = progress = NULL;
}
void set_note(const char *text) { gtk_label_set_text(GTK_LABEL(footer), text); }
void end_page(const char *note) {
  set_note(note);
  show_page();
}
void show_page(void) { gtk_widget_show_all(win); }
void line(const char *text, const char *css) {
  GtkWidget *w = label(text, css);
  gtk_label_set_line_wrap(GTK_LABEL(w), TRUE);
  gtk_label_set_line_wrap_mode(GTK_LABEL(w), PANGO_WRAP_WORD_CHAR);
  gtk_label_set_max_width_chars(GTK_LABEL(w), 64);
  if (!strcmp(css, "command"))
    gtk_label_set_selectable(GTK_LABEL(w), TRUE);
  add(container, w, 0);
}
void path_label(const char *text) {
  GtkWidget *w = label(text, "path");
  gtk_label_set_ellipsize(GTK_LABEL(w), PANGO_ELLIPSIZE_MIDDLE);
  gtk_label_set_max_width_chars(GTK_LABEL(w), 40);
  gtk_widget_set_tooltip_text(w, text);
  add(container, w, 1);
}
void row(void) {
  GtkWidget *b = box(0, 10);
  add(sheet, b, 0);
  container = b;
}
void end_row(void) { container = sheet; }
void gap(void) { add(container, box(0, 0), 1); }
static void wire(GtkWidget *b, int id, int enabled) {
  gtk_widget_set_sensitive(b, enabled);
  g_signal_connect(b, "clicked", G_CALLBACK(emit), GINT_TO_POINTER(id));
}
void action(const char *text, int id, int enabled, int expand,
            const char *css) {
  GtkWidget *b = gtk_button_new_with_label(text);
  wire(b, id, enabled);
  style(b, css);
  add(container, b, expand);
  if (enabled && !strcmp(css, "primary")) {
    gtk_widget_set_can_default(b, TRUE);
    gtk_widget_grab_default(b);
    gtk_widget_grab_focus(b);
  }
}
void card(int id, int kind, const char *title, const char *subtitle,
          int enabled) {
  GtkWidget *b = gtk_button_new(), *inner = box(0, 18), *lines = box(1, 5);
  style(b, "card");
  style(b, kind == 0 ? "gold" : kind == 1 ? "aqua" : "coral");
  wire(b, id, enabled);
  gtk_container_add(GTK_CONTAINER(b), inner);
  GtkWidget *icon = gtk_drawing_area_new();
  gtk_widget_set_size_request(icon, 62, 62);
  g_signal_connect(icon, "draw", G_CALLBACK(glyph), GINT_TO_POINTER(kind));
  add(inner, icon, 0);
  add(inner, lines, 1);
  gtk_widget_set_valign(lines, GTK_ALIGN_CENTER);
  add(lines, label(title, "cardtitle"), 0);
  GtkWidget *desc = label(subtitle, "sub");
  gtk_label_set_line_wrap(GTK_LABEL(desc), TRUE);
  gtk_label_set_max_width_chars(GTK_LABEL(desc), 45);
  add(lines, desc, 0);
  add(inner, label("›", "arrow"), 0);
  add(container, b, 0);
  if (enabled && kind == 0)
    gtk_widget_grab_focus(b);
}
static void truncate_combo(GtkWidget *w) {
  GList *list = gtk_cell_layout_get_cells(GTK_CELL_LAYOUT(w));
  if (list)
    g_object_set(list->data, "ellipsize", PANGO_ELLIPSIZE_END, "width-chars",
                 18, NULL);
  g_list_free(list);
}
void make_combo(int id, const char *items, int selected) {
  combo = gtk_combo_box_text_new();
  combo_id = id;
  truncate_combo(combo);
  char **parts = g_strsplit(items, "\n", -1);
  for (char **item = parts; *item; item++)
    gtk_combo_box_text_append_text(GTK_COMBO_BOX_TEXT(combo), *item);
  g_strfreev(parts);
  gtk_combo_box_set_active(GTK_COMBO_BOX(combo), selected);
  if (id)
    g_signal_connect(combo, "changed", G_CALLBACK(emit), GINT_TO_POINTER(id));
  add(container, combo, 1);
}
int selection(void) { return gtk_combo_box_get_active(GTK_COMBO_BOX(combo)); }
void set_selection(int index) {
  g_signal_handlers_block_by_func(combo, G_CALLBACK(emit),
                                  GINT_TO_POINTER(combo_id));
  gtk_combo_box_set_active(GTK_COMBO_BOX(combo), index);
  g_signal_handlers_unblock_by_func(combo, G_CALLBACK(emit),
                                    GINT_TO_POINTER(combo_id));
}
void make_entry(const char *placeholder, const char *value) {
  entry = gtk_entry_new();
  gtk_entry_set_placeholder_text(GTK_ENTRY(entry), placeholder);
  gtk_entry_set_text(GTK_ENTRY(entry), value);
  add(container, entry, 1);
}
char *entry_text(void) {
  return g_strdup(gtk_entry_get_text(GTK_ENTRY(entry)));
}
void paste(void) {
  gtk_editable_select_region(GTK_EDITABLE(entry), 0, -1);
  gtk_editable_paste_clipboard(GTK_EDITABLE(entry));
}
void copy_text(const char *text) {
  gtk_clipboard_set_text(gtk_clipboard_get(GDK_SELECTION_CLIPBOARD), text, -1);
}
void make_text(const char *text) {
  GtkWidget *scroll = gtk_scrolled_window_new(NULL, NULL);
  style(scroll, "ini");
  gtk_scrolled_window_set_min_content_height(GTK_SCROLLED_WINDOW(scroll), 110);
  text_view = gtk_text_view_new();
  gtk_text_view_set_monospace(GTK_TEXT_VIEW(text_view), TRUE);
  // Never insert visual hyphens in long Unreal binding names.
  gtk_text_view_set_wrap_mode(GTK_TEXT_VIEW(text_view), GTK_WRAP_NONE);
  gtk_container_add(GTK_CONTAINER(scroll), text_view);
  update_text(text);
  add(container, scroll, 1);
}
void update_text(const char *text) {
  gtk_text_buffer_set_text(gtk_text_view_get_buffer(GTK_TEXT_VIEW(text_view)),
                           text, -1);
}
char *read_text(void) {
  GtkTextBuffer *buf = gtk_text_view_get_buffer(GTK_TEXT_VIEW(text_view));
  GtkTextIter a, b;
  gtk_text_buffer_get_bounds(buf, &a, &b);
  return gtk_text_buffer_get_text(buf, &a, &b, TRUE);
}
void make_progress(void) {
  progress_label = label("Checking files…", "body");
  add(sheet, progress_label, 0);
  progress = gtk_progress_bar_new();
  add(sheet, progress, 0);
}
void progress_update(const char *text, int percent) {
  gtk_label_set_text(GTK_LABEL(progress_label), text);
  gtk_progress_bar_set_fraction(GTK_PROGRESS_BAR(progress), percent / 100.);
}
int next_action(void) {
  int id = pending;
  pending = 0;
  return id;
}
static gboolean wake_source(gpointer data) { return G_SOURCE_REMOVE; }
void wait_event(void) { g_main_context_iteration(NULL, TRUE); }
void wake_ui(void) { g_idle_add(wake_source, NULL); }
int ask(const char *title, const char *text, const char *ok) {
  GtkWidget *dialog =
      gtk_message_dialog_new(GTK_WINDOW(win), GTK_DIALOG_MODAL,
                             GTK_MESSAGE_OTHER, GTK_BUTTONS_NONE, "%s", title);
  gtk_message_dialog_format_secondary_text(GTK_MESSAGE_DIALOG(dialog), "%s",
                                           text);
  if (*ok)
    gtk_dialog_add_button(GTK_DIALOG(dialog), "Cancel", GTK_RESPONSE_CANCEL);
  gtk_dialog_add_button(GTK_DIALOG(dialog), *ok ? ok : "OK", GTK_RESPONSE_OK);
  gtk_dialog_set_default_response(GTK_DIALOG(dialog),
                                  *ok ? GTK_RESPONSE_CANCEL : GTK_RESPONSE_OK);
  int result = gtk_dialog_run(GTK_DIALOG(dialog));
  gtk_widget_destroy(dialog);
  return result == GTK_RESPONSE_OK;
}
char *browse(void) {
  GtkFileChooserNative *dialog = gtk_file_chooser_native_new(
      "Select your Steam library", GTK_WINDOW(win),
      GTK_FILE_CHOOSER_ACTION_SELECT_FOLDER, "Select", "Cancel");
  gtk_file_chooser_set_show_hidden(GTK_FILE_CHOOSER(dialog), TRUE);
  char *path = NULL;
  if (gtk_native_dialog_run(GTK_NATIVE_DIALOG(dialog)) == GTK_RESPONSE_ACCEPT)
    path = gtk_file_chooser_get_filename(GTK_FILE_CHOOSER(dialog));
  g_object_unref(dialog);
  return path;
}
static void field_changed(GtkComboBox *box, gpointer data) {
  int n = gtk_combo_box_get_active(box);
  if (n >= 0) {
    const char *value = g_ptr_array_index(values, n);
    gboolean fits = strlen(value) < 65535;
    gtk_entry_set_text(GTK_ENTRY(field_value),
                       fits ? value : "Use Full INI for this long value.");
    gtk_widget_set_sensitive(field_value, fits);
    gtk_dialog_set_response_sensitive(GTK_DIALOG(field_dialog), GTK_RESPONSE_OK,
                                      fits);
  }
}
void field_start(void) {
  field_dialog = gtk_dialog_new_with_buttons(
      "Edit a setting", GTK_WINDOW(win), GTK_DIALOG_MODAL, "Cancel",
      GTK_RESPONSE_CANCEL, "Use value", GTK_RESPONSE_OK, NULL);
  gtk_window_set_default_size(GTK_WINDOW(field_dialog), 560, -1);
  GtkWidget *panel = box(1, 12);
  gtk_container_set_border_width(GTK_CONTAINER(panel), 20);
  add(gtk_dialog_get_content_area(GTK_DIALOG(field_dialog)), panel, 1);
  add(panel, label("SECTION   /   SETTING", "category"), 0);
  field_box = gtk_combo_box_text_new();
  truncate_combo(field_box);
  add(panel, field_box, 0);
  add(panel, label("VALUE", "category"), 0);
  field_value = gtk_entry_new();
  add(panel, field_value, 0);
  add(panel,
      label("Review the change in the editor, then choose Apply.", "sub"), 0);
  values = g_ptr_array_new_with_free_func(g_free);
  g_signal_connect(field_box, "changed", G_CALLBACK(field_changed), NULL);
}
void field_add(const char *name, const char *value) {
  gtk_combo_box_text_append_text(GTK_COMBO_BOX_TEXT(field_box), name);
  g_ptr_array_add(values, g_strdup(value));
}
char *field_run(int *index) {
  gtk_combo_box_set_active(GTK_COMBO_BOX(field_box), 0);
  gtk_widget_show_all(field_dialog);
  char *result = NULL;
  if (gtk_dialog_run(GTK_DIALOG(field_dialog)) == GTK_RESPONSE_OK) {
    *index = gtk_combo_box_get_active(GTK_COMBO_BOX(field_box));
    result = g_strdup(gtk_entry_get_text(GTK_ENTRY(field_value)));
  }
  gtk_widget_destroy(field_dialog);
  g_ptr_array_free(values, TRUE);
  return result;
}
