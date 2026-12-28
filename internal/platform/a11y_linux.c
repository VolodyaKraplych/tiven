//go:build linux && !android

#if defined(__linux__) && !defined(__ANDROID__)
#define _GNU_SOURCE
#include "a11y_linux.h"

#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

typedef uint32_t dbus_bool_t;
typedef struct DBusConnection DBusConnection;
typedef struct DBusMessage DBusMessage;

typedef struct {
  const char *name;
  const char *message;
  unsigned int dummy1 : 1;
  unsigned int dummy2 : 1;
  unsigned int dummy3 : 1;
  unsigned int dummy4 : 1;
  unsigned int dummy5 : 1;
  void *padding1;
} A11yDBusError;

typedef struct {
  void *dummy1;
  void *dummy2;
  uint32_t dummy3;
  int dummy4, dummy5, dummy6, dummy7, dummy8, dummy9, dummy10, dummy11;
  int pad1;
  void *pad2;
  void *pad3;
} A11yDBusIter;

#define A11Y_DBUS_BUS_SESSION 0
#define A11Y_DBUS_TYPE_INT32 ((int)'i')
#define A11Y_DBUS_TYPE_STRING ((int)'s')
#define A11Y_DBUS_TYPE_VARIANT ((int)'v')

typedef dbus_bool_t (*pfn_a_threads_init)(void);
typedef void (*pfn_a_err_init)(A11yDBusError *);
typedef void (*pfn_a_err_free)(A11yDBusError *);
typedef dbus_bool_t (*pfn_a_err_is_set)(const A11yDBusError *);
typedef DBusConnection *(*pfn_a_bus_get_priv)(int, A11yDBusError *);
typedef DBusConnection *(*pfn_a_conn_open_priv)(const char *, A11yDBusError *);
typedef dbus_bool_t (*pfn_a_bus_register)(DBusConnection *, A11yDBusError *);
typedef void (*pfn_a_conn_close)(DBusConnection *);
typedef void (*pfn_a_conn_unref)(DBusConnection *);
typedef void (*pfn_a_conn_flush)(DBusConnection *);
typedef dbus_bool_t (*pfn_a_conn_send)(DBusConnection *, DBusMessage *, uint32_t *);
typedef DBusMessage *(*pfn_a_msg_new_call)(const char *, const char *, const char *, const char *);
typedef DBusMessage *(*pfn_a_msg_new_sig)(const char *, const char *, const char *);
typedef void (*pfn_a_msg_unref)(DBusMessage *);
typedef DBusMessage *(*pfn_a_send_reply)(DBusConnection *, DBusMessage *, int, A11yDBusError *);
typedef dbus_bool_t (*pfn_a_iter_init)(DBusMessage *, A11yDBusIter *);
typedef int (*pfn_a_iter_type)(A11yDBusIter *);
typedef void (*pfn_a_iter_basic)(A11yDBusIter *, void *);
typedef void (*pfn_a_iter_init_app)(DBusMessage *, A11yDBusIter *);
typedef dbus_bool_t (*pfn_a_iter_app_basic)(A11yDBusIter *, int, const void *);
typedef dbus_bool_t (*pfn_a_iter_open_c)(A11yDBusIter *, int, const char *, A11yDBusIter *);
typedef dbus_bool_t (*pfn_a_iter_close_c)(A11yDBusIter *, A11yDBusIter *);

static struct {
  int active;
  char status[64];
  char app_name[64];
  void *lib;
  DBusConnection *a11y_conn;
  pfn_a_threads_init threads_init;
  pfn_a_err_init err_init;
  pfn_a_err_free err_free;
  pfn_a_err_is_set err_is_set;
  pfn_a_bus_get_priv bus_get_priv;
  pfn_a_conn_open_priv conn_open_priv;
  pfn_a_bus_register bus_register;
  pfn_a_conn_close conn_close;
  pfn_a_conn_unref conn_unref;
  pfn_a_conn_flush conn_flush;
  pfn_a_conn_send conn_send;
  pfn_a_msg_new_call msg_new_call;
  pfn_a_msg_new_sig msg_new_sig;
  pfn_a_msg_unref msg_unref;
  pfn_a_send_reply send_reply;
  pfn_a_iter_init iter_init;
  pfn_a_iter_type iter_type;
  pfn_a_iter_basic iter_basic;
  pfn_a_iter_init_app iter_init_app;
  pfn_a_iter_app_basic iter_app_basic;
  pfn_a_iter_open_c iter_open_c;
  pfn_a_iter_close_c iter_close_c;
} g_a11y = {0};

int a11y_init(const char *app_name) {
  if (g_a11y.active)
    return 1;
  snprintf(g_a11y.status, sizeof(g_a11y.status), "offline");
  snprintf(g_a11y.app_name, sizeof(g_a11y.app_name), "%s", app_name ? app_name : "UI Engine");

  g_a11y.lib = dlopen("libdbus-1.so.3", RTLD_LAZY | RTLD_LOCAL);
  if (!g_a11y.lib)
    g_a11y.lib = dlopen("libdbus-1.so", RTLD_LAZY | RTLD_LOCAL);
  if (!g_a11y.lib) {
    snprintf(g_a11y.status, sizeof(g_a11y.status), "no libdbus");
    return 0;
  }

  g_a11y.threads_init = (pfn_a_threads_init)dlsym(g_a11y.lib, "dbus_threads_init_default");
  g_a11y.err_init = (pfn_a_err_init)dlsym(g_a11y.lib, "dbus_error_init");
  g_a11y.err_free = (pfn_a_err_free)dlsym(g_a11y.lib, "dbus_error_free");
  g_a11y.err_is_set = (pfn_a_err_is_set)dlsym(g_a11y.lib, "dbus_error_is_set");
  g_a11y.bus_get_priv = (pfn_a_bus_get_priv)dlsym(g_a11y.lib, "dbus_bus_get_private");
  g_a11y.conn_open_priv = (pfn_a_conn_open_priv)dlsym(g_a11y.lib, "dbus_connection_open_private");
  g_a11y.bus_register = (pfn_a_bus_register)dlsym(g_a11y.lib, "dbus_bus_register");
  g_a11y.conn_close = (pfn_a_conn_close)dlsym(g_a11y.lib, "dbus_connection_close");
  g_a11y.conn_unref = (pfn_a_conn_unref)dlsym(g_a11y.lib, "dbus_connection_unref");
  g_a11y.conn_flush = (pfn_a_conn_flush)dlsym(g_a11y.lib, "dbus_connection_flush");
  g_a11y.conn_send = (pfn_a_conn_send)dlsym(g_a11y.lib, "dbus_connection_send");
  g_a11y.msg_new_call = (pfn_a_msg_new_call)dlsym(g_a11y.lib, "dbus_message_new_method_call");
  g_a11y.msg_new_sig = (pfn_a_msg_new_sig)dlsym(g_a11y.lib, "dbus_message_new_signal");
  g_a11y.msg_unref = (pfn_a_msg_unref)dlsym(g_a11y.lib, "dbus_message_unref");
  g_a11y.send_reply =
      (pfn_a_send_reply)dlsym(g_a11y.lib, "dbus_connection_send_with_reply_and_block");
  g_a11y.iter_init = (pfn_a_iter_init)dlsym(g_a11y.lib, "dbus_message_iter_init");
  g_a11y.iter_type = (pfn_a_iter_type)dlsym(g_a11y.lib, "dbus_message_iter_get_arg_type");
  g_a11y.iter_basic = (pfn_a_iter_basic)dlsym(g_a11y.lib, "dbus_message_iter_get_basic");
  g_a11y.iter_init_app = (pfn_a_iter_init_app)dlsym(g_a11y.lib, "dbus_message_iter_init_append");
  g_a11y.iter_app_basic = (pfn_a_iter_app_basic)dlsym(g_a11y.lib, "dbus_message_iter_append_basic");
  g_a11y.iter_open_c = (pfn_a_iter_open_c)dlsym(g_a11y.lib, "dbus_message_iter_open_container");
  g_a11y.iter_close_c = (pfn_a_iter_close_c)dlsym(g_a11y.lib, "dbus_message_iter_close_container");

  if (g_a11y.threads_init)
    g_a11y.threads_init();
  if (!g_a11y.err_init || !g_a11y.bus_get_priv || !g_a11y.msg_new_call || !g_a11y.send_reply) {
    snprintf(g_a11y.status, sizeof(g_a11y.status), "dbus symbols missing");
    return 0;
  }

  A11yDBusError err;
  g_a11y.err_init(&err);
  DBusConnection *sess = g_a11y.bus_get_priv(A11Y_DBUS_BUS_SESSION, &err);
  if (!sess || g_a11y.err_is_set(&err)) {
    if (g_a11y.err_is_set(&err))
      g_a11y.err_free(&err);
    snprintf(g_a11y.status, sizeof(g_a11y.status), "no session bus");
    return 0;
  }

  DBusMessage *req =
      g_a11y.msg_new_call("org.a11y.Bus", "/org/a11y/bus", "org.a11y.Bus", "GetAddress");
  DBusMessage *rep = req ? g_a11y.send_reply(sess, req, 200, &err) : NULL;
  if (req)
    g_a11y.msg_unref(req);

  char addr[256] = {0};
  if (rep) {
    A11yDBusIter it;
    if (g_a11y.iter_init(rep, &it) && g_a11y.iter_type(&it) == A11Y_DBUS_TYPE_STRING) {
      const char *s = NULL;
      g_a11y.iter_basic(&it, &s);
      if (s && s[0])
        snprintf(addr, sizeof(addr), "%s", s);
    }
    g_a11y.msg_unref(rep);
  } else if (g_a11y.err_is_set(&err)) {
    g_a11y.err_free(&err);
  }

  g_a11y.conn_close(sess);
  g_a11y.conn_unref(sess);

  if (!addr[0] || !g_a11y.conn_open_priv || !g_a11y.bus_register) {
    snprintf(g_a11y.status, sizeof(g_a11y.status), "AT-SPI2 inactive");
    return 0;
  }

  g_a11y.err_init(&err);
  g_a11y.a11y_conn = g_a11y.conn_open_priv(addr, &err);
  if (!g_a11y.a11y_conn || g_a11y.err_is_set(&err)) {
    if (g_a11y.err_is_set(&err))
      g_a11y.err_free(&err);
    snprintf(g_a11y.status, sizeof(g_a11y.status), "AT-SPI2 unreachable");
    return 0;
  }
  if (!g_a11y.bus_register(g_a11y.a11y_conn, &err)) {
    if (g_a11y.err_is_set(&err))
      g_a11y.err_free(&err);
    g_a11y.conn_close(g_a11y.a11y_conn);
    g_a11y.conn_unref(g_a11y.a11y_conn);
    g_a11y.a11y_conn = NULL;
    snprintf(g_a11y.status, sizeof(g_a11y.status), "AT-SPI2 reg failed");
    return 0;
  }

  g_a11y.active = 1;
  snprintf(g_a11y.status, sizeof(g_a11y.status), "AT-SPI2 active");
  return 1;
}

void a11y_announce_focus(const char *role, const char *name) {
  if (!g_a11y.active || !g_a11y.a11y_conn || !g_a11y.msg_new_sig)
    return;
  if (!role)
    role = "widget";
  if (!name)
    name = "";

  DBusMessage *sig =
      g_a11y.msg_new_sig("/org/a11y/atspi/accessible/root", "org.a11y.atspi.Event.Focus", "Focus");
  if (!sig)
    return;

  A11yDBusIter args, var;
  g_a11y.iter_init_app(sig, &args);
  int32_t d1 = 1, d2 = 0;
  g_a11y.iter_app_basic(&args, A11Y_DBUS_TYPE_STRING, &role);
  g_a11y.iter_app_basic(&args, A11Y_DBUS_TYPE_INT32, &d1);
  g_a11y.iter_app_basic(&args, A11Y_DBUS_TYPE_INT32, &d2);
  g_a11y.iter_open_c(&args, A11Y_DBUS_TYPE_VARIANT, "s", &var);
  g_a11y.iter_app_basic(&var, A11Y_DBUS_TYPE_STRING, &name);
  g_a11y.iter_close_c(&args, &var);

  g_a11y.conn_send(g_a11y.a11y_conn, sig, NULL);
  if (g_a11y.conn_flush)
    g_a11y.conn_flush(g_a11y.a11y_conn);
  g_a11y.msg_unref(sig);
}

void a11y_shutdown(void) {
  if (g_a11y.a11y_conn) {
    if (g_a11y.conn_close)
      g_a11y.conn_close(g_a11y.a11y_conn);
    if (g_a11y.conn_unref)
      g_a11y.conn_unref(g_a11y.a11y_conn);
    g_a11y.a11y_conn = NULL;
  }
  g_a11y.active = 0;
  snprintf(g_a11y.status, sizeof(g_a11y.status), "offline");
}

int a11y_is_active(void) { return g_a11y.active; }
const char *a11y_status(void) { return g_a11y.status[0] ? g_a11y.status : "offline"; }

#endif /* __linux__ && !__ANDROID__ */
