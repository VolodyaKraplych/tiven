//go:build linux && !android

#if defined(__linux__) && !defined(__ANDROID__)
#define _GNU_SOURCE
#include "notify_linux.h"

#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

/* Minimal libdbus-1 ABI definitions loaded via dlopen. */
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
} DBusErrorLite;

typedef struct {
  void *dummy1;
  void *dummy2;
  uint32_t dummy3;
  int dummy4;
  int dummy5;
  int dummy6;
  int dummy7;
  int dummy8;
  int dummy9;
  int dummy10;
  int dummy11;
  int pad1;
  void *pad2;
  void *pad3;
} DBusMessageIterLite;

#define DBUS_BUS_SESSION_N 0
#define DBUS_TYPE_BYTE_N ((int)'y')
#define DBUS_TYPE_INT32_N ((int)'i')
#define DBUS_TYPE_UINT32_N ((int)'u')
#define DBUS_TYPE_STRING_N ((int)'s')
#define DBUS_TYPE_ARRAY_N ((int)'a')
#define DBUS_TYPE_VARIANT_N ((int)'v')
#define DBUS_TYPE_DICT_ENTRY_N ((int)'e')

typedef void (*pfn_n_err_init)(DBusErrorLite *);
typedef void (*pfn_n_err_free)(DBusErrorLite *);
typedef dbus_bool_t (*pfn_n_err_is_set)(const DBusErrorLite *);
typedef DBusConnection *(*pfn_n_bus_get)(int, DBusErrorLite *);
typedef DBusMessage *(*pfn_n_msg_new_call)(const char *, const char *, const char *, const char *);
typedef void (*pfn_n_msg_unref)(DBusMessage *);
typedef void (*pfn_n_iter_init_append)(DBusMessage *, DBusMessageIterLite *);
typedef dbus_bool_t (*pfn_n_iter_append_basic)(DBusMessageIterLite *, int, const void *);
typedef dbus_bool_t (*pfn_n_iter_open_cont)(DBusMessageIterLite *, int, const char *,
                                            DBusMessageIterLite *);
typedef dbus_bool_t (*pfn_n_iter_close_cont)(DBusMessageIterLite *, DBusMessageIterLite *);
typedef DBusMessage *(*pfn_n_send_reply)(DBusConnection *, DBusMessage *, int, DBusErrorLite *);
typedef dbus_bool_t (*pfn_n_iter_init)(DBusMessage *, DBusMessageIterLite *);
typedef int (*pfn_n_iter_get_arg_type)(DBusMessageIterLite *);
typedef void (*pfn_n_iter_get_basic)(DBusMessageIterLite *, void *);

typedef struct {
  int loaded;
  void *lib;
  DBusConnection *conn;
  pfn_n_err_init err_init;
  pfn_n_err_free err_free;
  pfn_n_err_is_set err_is_set;
  pfn_n_bus_get bus_get;
  pfn_n_msg_new_call msg_new_call;
  pfn_n_msg_unref msg_unref;
  pfn_n_iter_init_append iter_init_append;
  pfn_n_iter_append_basic iter_append_basic;
  pfn_n_iter_open_cont iter_open_cont;
  pfn_n_iter_close_cont iter_close_cont;
  pfn_n_send_reply send_reply;
  pfn_n_iter_init iter_init;
  pfn_n_iter_get_arg_type iter_get_arg_type;
  pfn_n_iter_get_basic iter_get_basic;
} NotifyDBus;

static NotifyDBus g_nd = {0};

static int notify_ensure_dbus(void) {
  if (g_nd.loaded)
    return g_nd.conn != NULL;
  g_nd.loaded = 1;

  g_nd.lib = dlopen("libdbus-1.so.3", RTLD_LAZY | RTLD_LOCAL);
  if (!g_nd.lib)
    g_nd.lib = dlopen("libdbus-1.so", RTLD_LAZY | RTLD_LOCAL);
  if (!g_nd.lib)
    return 0;

  g_nd.err_init = (pfn_n_err_init)dlsym(g_nd.lib, "dbus_error_init");
  g_nd.err_free = (pfn_n_err_free)dlsym(g_nd.lib, "dbus_error_free");
  g_nd.err_is_set = (pfn_n_err_is_set)dlsym(g_nd.lib, "dbus_error_is_set");
  dbus_bool_t (*p_ti)(void) = (dbus_bool_t (*)(void))dlsym(g_nd.lib, "dbus_threads_init_default");
  if (p_ti)
    p_ti();
  g_nd.bus_get = (pfn_n_bus_get)dlsym(g_nd.lib, "dbus_bus_get_private");
  if (!g_nd.bus_get)
    g_nd.bus_get = (pfn_n_bus_get)dlsym(g_nd.lib, "dbus_bus_get");
  g_nd.msg_new_call = (pfn_n_msg_new_call)dlsym(g_nd.lib, "dbus_message_new_method_call");
  g_nd.msg_unref = (pfn_n_msg_unref)dlsym(g_nd.lib, "dbus_message_unref");
  g_nd.iter_init_append = (pfn_n_iter_init_append)dlsym(g_nd.lib, "dbus_message_iter_init_append");
  g_nd.iter_append_basic =
      (pfn_n_iter_append_basic)dlsym(g_nd.lib, "dbus_message_iter_append_basic");
  g_nd.iter_open_cont = (pfn_n_iter_open_cont)dlsym(g_nd.lib, "dbus_message_iter_open_container");
  g_nd.iter_close_cont =
      (pfn_n_iter_close_cont)dlsym(g_nd.lib, "dbus_message_iter_close_container");
  g_nd.send_reply = (pfn_n_send_reply)dlsym(g_nd.lib, "dbus_connection_send_with_reply_and_block");
  g_nd.iter_init = (pfn_n_iter_init)dlsym(g_nd.lib, "dbus_message_iter_init");
  g_nd.iter_get_arg_type =
      (pfn_n_iter_get_arg_type)dlsym(g_nd.lib, "dbus_message_iter_get_arg_type");
  g_nd.iter_get_basic = (pfn_n_iter_get_basic)dlsym(g_nd.lib, "dbus_message_iter_get_basic");

  if (!g_nd.err_init || !g_nd.bus_get || !g_nd.msg_new_call || !g_nd.send_reply ||
      !g_nd.iter_init_append || !g_nd.iter_append_basic || !g_nd.iter_open_cont ||
      !g_nd.iter_close_cont) {
    return 0;
  }

  DBusErrorLite err;
  g_nd.err_init(&err);
  g_nd.conn = g_nd.bus_get(DBUS_BUS_SESSION_N, &err);
  if (g_nd.err_is_set(&err)) {
    g_nd.err_free(&err);
    g_nd.conn = NULL;
    return 0;
  }
  return g_nd.conn != NULL;
}

uint32_t ui_notify_send(const char *app_name, uint32_t replaces_id, const char *app_icon,
                        const char *summary, const char *body, int urgency, int timeout_ms) {
  if (!notify_ensure_dbus())
    return 0;

  if (!app_name)
    app_name = "UI Engine";
  if (!app_icon)
    app_icon = "dialog-information";
  if (!summary)
    summary = "";
  if (!body)
    body = "";
  if (urgency < 0)
    urgency = 0;
  if (urgency > 2)
    urgency = 2;

  DBusMessage *msg =
      g_nd.msg_new_call("org.freedesktop.Notifications", "/org/freedesktop/Notifications",
                        "org.freedesktop.Notifications", "Notify");
  if (!msg)
    return 0;

  DBusMessageIterLite args, actions, hints, entry, var;
  g_nd.iter_init_append(msg, &args);

  /* app_name (s) */
  g_nd.iter_append_basic(&args, DBUS_TYPE_STRING_N, &app_name);
  /* replaces_id (u) */
  g_nd.iter_append_basic(&args, DBUS_TYPE_UINT32_N, &replaces_id);
  /* app_icon (s) */
  g_nd.iter_append_basic(&args, DBUS_TYPE_STRING_N, &app_icon);
  /* summary (s) */
  g_nd.iter_append_basic(&args, DBUS_TYPE_STRING_N, &summary);
  /* body (s) */
  g_nd.iter_append_basic(&args, DBUS_TYPE_STRING_N, &body);
  /* actions (as): empty array */
  g_nd.iter_open_cont(&args, DBUS_TYPE_ARRAY_N, "s", &actions);
  g_nd.iter_close_cont(&args, &actions);
  /* hints (a{sv}): urgency byte */
  g_nd.iter_open_cont(&args, DBUS_TYPE_ARRAY_N, "{sv}", &hints);
  g_nd.iter_open_cont(&hints, DBUS_TYPE_DICT_ENTRY_N, NULL, &entry);
  const char *k_urg = "urgency";
  uint8_t u_val = (uint8_t)urgency;
  g_nd.iter_append_basic(&entry, DBUS_TYPE_STRING_N, &k_urg);
  g_nd.iter_open_cont(&entry, DBUS_TYPE_VARIANT_N, "y", &var);
  g_nd.iter_append_basic(&var, DBUS_TYPE_BYTE_N, &u_val);
  g_nd.iter_close_cont(&entry, &var);
  g_nd.iter_close_cont(&hints, &entry);
  g_nd.iter_close_cont(&args, &hints);
  /* expire_timeout (i) */
  int32_t tout = (int32_t)timeout_ms;
  g_nd.iter_append_basic(&args, DBUS_TYPE_INT32_N, &tout);

  DBusErrorLite err;
  g_nd.err_init(&err);
  DBusMessage *reply = g_nd.send_reply(g_nd.conn, msg, 400, &err);
  g_nd.msg_unref(msg);

  uint32_t notif_id = 0;
  if (reply) {
    if (g_nd.iter_init && g_nd.iter_get_arg_type && g_nd.iter_get_basic) {
      DBusMessageIterLite riter;
      if (g_nd.iter_init(reply, &riter) && g_nd.iter_get_arg_type(&riter) == DBUS_TYPE_UINT32_N) {
        g_nd.iter_get_basic(&riter, &notif_id);
      }
    }
    g_nd.msg_unref(reply);
  } else if (g_nd.err_is_set(&err)) {
    g_nd.err_free(&err);
  }
  return notif_id;
}

#endif /* __linux__ && !__ANDROID__ */
