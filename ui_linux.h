#pragma once
#include <gtk/gtk.h>
#include <stdlib.h>

int start_ui(const void *icon, size_t length, const char *theme);
void new_page(const char *section, const char *status, int editor);
void end_page(const char *note);
void line(const char *value, const char *style);
void row(void);
void end_row(void);
void gap(void);
void action(const char *text, int id, int enabled, int expand,
            const char *style);
void card(int id, int kind, const char *title, const char *subtitle,
          int enabled);
void path_label(const char *text);
void make_combo(int id, const char *items, int selected);
int selection(void);
void set_selection(int index);
void make_entry(const char *placeholder, const char *value);
char *entry_text(void);
void paste(void);
void copy_text(const char *value);
void make_text(const char *text);
char *read_text(void);
void update_text(const char *text);
void set_note(const char *text);
void make_progress(void);
void progress_update(const char *label, int percent);
void show_page(void);
int next_action(void);
int ask(const char *title, const char *text, const char *ok);
char *browse(void);
void field_start(void);
void field_add(const char *field, const char *value);
char *field_run(int *index);
void wait_event(void);
void wake_ui(void);
