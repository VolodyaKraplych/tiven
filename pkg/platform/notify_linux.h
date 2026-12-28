#ifndef NOTIFY_LINUX_H
#define NOTIFY_LINUX_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* Urgency levels per Desktop Notifications Specification */
#define UI_NOTIFY_LOW 0
#define UI_NOTIFY_NORMAL 1
#define UI_NOTIFY_CRITICAL 2

/* Sends a desktop notification via org.freedesktop.Notifications over DBus
   using dlopen("libdbus-1.so.3"). Returns >0 notification ID, or <=0 on failure. */
uint32_t ui_notify_send(const char *app_name, uint32_t replaces_id, const char *app_icon,
                        const char *summary, const char *body, int urgency, int timeout_ms);

#ifdef __cplusplus
}
#endif

#endif
