#ifndef A11Y_LINUX_H
#define A11Y_LINUX_H

#ifdef __cplusplus
extern "C" {
#endif

/* Initialize AT-SPI2 accessibility bridge via dlopen("libdbus-1.so.3").
   Queries org.a11y.Bus.GetAddress on session bus and connects to the accessibility bus if active.
 */
int a11y_init(const char *app_name);
void a11y_shutdown(void);
int a11y_is_active(void);
const char *a11y_status(void);

/* Emit a focus/state change event over AT-SPI2 DBus when keyboard focus or active widget changes.
 */
void a11y_announce_focus(const char *role, const char *name);

#ifdef __cplusplus
}
#endif

#endif
