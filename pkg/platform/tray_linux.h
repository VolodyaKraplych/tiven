#ifndef TRAY_LINUX_H
#define TRAY_LINUX_H

/* Linux system tray (org.kde.StatusNotifierItem and com.canonical.dbusmenu)
   loaded dynamically via dlopen("libdbus-1.so.3"). */

#define TRAY_EVT_NONE 0
#define TRAY_EVT_ACTIVATE 1
#define TRAY_EVT_PALETTE 2
#define TRAY_EVT_THEME 3
#define TRAY_EVT_TOAST 4
#define TRAY_EVT_QUIT 5

int tray_linux_init(const char *app_id, const char *title, const char *tooltip);
void tray_linux_shutdown(void);
int tray_linux_is_active(void);
int tray_linux_poll_event(void);
const char *tray_linux_status(void);
void tray_set_tooltip(const char *title, const char *subtitle);
void tray_set_status(const char *status);

#endif /* TRAY_LINUX_H */
