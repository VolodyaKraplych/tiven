//go:build linux && !android

#if defined(__linux__) && !defined(__ANDROID__)
#define _GNU_SOURCE
#include "tray_linux.h"

#include <dlfcn.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

/* Minimal libdbus-1 ABI declarations (no <dbus/dbus.h> needed) */
typedef uint32_t dbus_bool_t;
typedef int32_t dbus_int32_t;
typedef uint32_t dbus_uint32_t;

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
} DBusError;

typedef struct {
  void *dummy1;
  void *dummy2;
  dbus_uint32_t dummy3;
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
} DBusMessageIter;

typedef enum {
  DBUS_HANDLER_RESULT_HANDLED = 0,
  DBUS_HANDLER_RESULT_NOT_YET_HANDLED = 1,
  DBUS_HANDLER_RESULT_NEED_MEMORY = 2
} DBusHandlerResult;

typedef void (*DBusObjectPathUnregisterFunction)(DBusConnection *, void *);
typedef DBusHandlerResult (*DBusObjectPathMessageFunction)(DBusConnection *, DBusMessage *, void *);

typedef struct {
  DBusObjectPathUnregisterFunction unregister_function;
  DBusObjectPathMessageFunction message_function;
  void (*dbus_internal_pad1)(void *);
  void (*dbus_internal_pad2)(void *);
  void (*dbus_internal_pad3)(void *);
  void (*dbus_internal_pad4)(void *);
} DBusObjectPathVTable;

#define DBUS_BUS_SESSION 0
#define DBUS_TYPE_BYTE ((int)'y')
#define DBUS_TYPE_BOOLEAN ((int)'b')
#define DBUS_TYPE_INT32 ((int)'i')
#define DBUS_TYPE_UINT32 ((int)'u')
#define DBUS_TYPE_STRING ((int)'s')
#define DBUS_TYPE_OBJECT_PATH ((int)'o')
#define DBUS_TYPE_VARIANT ((int)'v')
#define DBUS_TYPE_ARRAY ((int)'a')
#define DBUS_TYPE_STRUCT ((int)'r')
#define DBUS_TYPE_DICT_ENTRY ((int)'e')

typedef struct {
  void *lib;
  DBusConnection *conn;
  int active;
  char bus_name[96];
  char app_id[64];
  char title[96];
  char tooltip[160];
  char status_msg[128];
  uint8_t icon_argb[24 * 24 * 4]; /* Big-endian ARGB32 per SNI spec */
  int evt_q[16];
  int evt_head;
  int evt_tail;

  void (*error_init)(DBusError *);
  void (*error_free)(DBusError *);
  dbus_bool_t (*error_is_set)(const DBusError *);
  DBusConnection *(*bus_get)(int, DBusError *);
  int (*bus_request_name)(DBusConnection *, const char *, unsigned int, DBusError *);
  dbus_bool_t (*conn_register_obj)(DBusConnection *, const char *, const DBusObjectPathVTable *,
                                   void *);
  void (*conn_unregister_obj)(DBusConnection *, const char *);
  dbus_bool_t (*conn_read_write_dispatch)(DBusConnection *, int);
  dbus_bool_t (*conn_send)(DBusConnection *, DBusMessage *, dbus_uint32_t *);
  void (*conn_flush)(DBusConnection *);
  DBusMessage *(*msg_new_method_call)(const char *, const char *, const char *, const char *);
  DBusMessage *(*msg_new_method_return)(DBusMessage *);
  DBusMessage *(*msg_new_error)(DBusMessage *, const char *, const char *);
  void (*msg_unref)(DBusMessage *);
  dbus_bool_t (*msg_is_method_call)(DBusMessage *, const char *, const char *);
  dbus_bool_t (*iter_init)(DBusMessage *, DBusMessageIter *);
  int (*iter_get_arg_type)(DBusMessageIter *);
  void (*iter_get_basic)(DBusMessageIter *, void *);
  dbus_bool_t (*iter_next)(DBusMessageIter *);
  void (*iter_init_append)(DBusMessage *, DBusMessageIter *);
  dbus_bool_t (*iter_append_basic)(DBusMessageIter *, int, const void *);
  dbus_bool_t (*iter_open_container)(DBusMessageIter *, int, const char *, DBusMessageIter *);
  dbus_bool_t (*iter_close_container)(DBusMessageIter *, DBusMessageIter *);
  dbus_bool_t (*iter_append_fixed_array)(DBusMessageIter *, int, const void *, int);
} TrayCtx;

static TrayCtx g_tray;

static void push_evt(int ev) {
  int next = (g_tray.evt_head + 1) & 15;
  if (next != g_tray.evt_tail) {
    g_tray.evt_q[g_tray.evt_head] = ev;
    g_tray.evt_head = next;
  }
}

/* Generate 24x24 diamond icon in network byte order (ARGB32). */
static void generate_tray_icon(uint8_t *dst) {
  const int S = 24;
  for (int y = 0; y < S; y++) {
    for (int x = 0; x < S; x++) {
      float fx = ((float)x + 0.5f) - 12.0f;
      float fy = ((float)y + 0.5f) - 12.0f;
      float d = fabsf(fx) + fabsf(fy); /* diamond SDF */
      float outer = d - 9.8f;
      float inner = d - 4.2f;
      uint8_t a = 0, r = 0, g = 0, b = 0;
      if (outer < 0.8f) {
        float cov = 1.0f - (outer + 0.8f) / 1.6f;
        if (cov < 0.0f)
          cov = 0.0f;
        if (cov > 1.0f)
          cov = 1.0f;
        a = (uint8_t)(cov * 255.0f);
        if (inner < 0.0f) {
          r = 240;
          g = 250;
          b = 255;
        } else {
          float t = (float)y / (float)S;
          r = (uint8_t)(56.0f * (1.0f - t) + 14.0f * t);
          g = (uint8_t)(189.0f * (1.0f - t) + 165.0f * t);
          b = (uint8_t)(248.0f * (1.0f - t) + 233.0f * t);
        }
      }
      int idx = (y * S + x) * 4;
      dst[idx + 0] = a;
      dst[idx + 1] = r;
      dst[idx + 2] = g;
      dst[idx + 3] = b;
    }
  }
}

static void append_variant_string(DBusMessageIter *it, const char *s) {
  DBusMessageIter v;
  g_tray.iter_open_container(it, DBUS_TYPE_VARIANT, "s", &v);
  g_tray.iter_append_basic(&v, DBUS_TYPE_STRING, &s);
  g_tray.iter_close_container(it, &v);
}

static void append_variant_bool(DBusMessageIter *it, dbus_bool_t b) {
  DBusMessageIter v;
  g_tray.iter_open_container(it, DBUS_TYPE_VARIANT, "b", &v);
  g_tray.iter_append_basic(&v, DBUS_TYPE_BOOLEAN, &b);
  g_tray.iter_close_container(it, &v);
}

static void append_variant_objpath(DBusMessageIter *it, const char *p) {
  DBusMessageIter v;
  g_tray.iter_open_container(it, DBUS_TYPE_VARIANT, "o", &v);
  g_tray.iter_append_basic(&v, DBUS_TYPE_OBJECT_PATH, &p);
  g_tray.iter_close_container(it, &v);
}

static void append_variant_uint32(DBusMessageIter *it, dbus_uint32_t u) {
  DBusMessageIter v;
  g_tray.iter_open_container(it, DBUS_TYPE_VARIANT, "u", &v);
  g_tray.iter_append_basic(&v, DBUS_TYPE_UINT32, &u);
  g_tray.iter_close_container(it, &v);
}

static void append_icon_pixmap_array(DBusMessageIter *parent) {
  DBusMessageIter arr, st, bytes;
  g_tray.iter_open_container(parent, DBUS_TYPE_ARRAY, "(iiay)", &arr);
  g_tray.iter_open_container(&arr, DBUS_TYPE_STRUCT, NULL, &st);
  dbus_int32_t w = 24, h = 24;
  g_tray.iter_append_basic(&st, DBUS_TYPE_INT32, &w);
  g_tray.iter_append_basic(&st, DBUS_TYPE_INT32, &h);
  g_tray.iter_open_container(&st, DBUS_TYPE_ARRAY, "y", &bytes);
  const uint8_t *ptr = g_tray.icon_argb;
  g_tray.iter_append_fixed_array(&bytes, DBUS_TYPE_BYTE, &ptr, 24 * 24 * 4);
  g_tray.iter_close_container(&st, &bytes);
  g_tray.iter_close_container(&arr, &st);
  g_tray.iter_close_container(parent, &arr);
}

static void append_sni_property_value(DBusMessageIter *it, const char *prop) {
  if (strcmp(prop, "Category") == 0) {
    append_variant_string(it, "ApplicationStatus");
  } else if (strcmp(prop, "Id") == 0) {
    append_variant_string(it, g_tray.app_id);
  } else if (strcmp(prop, "Title") == 0) {
    append_variant_string(it, g_tray.title);
  } else if (strcmp(prop, "Status") == 0) {
    append_variant_string(it, "Active");
  } else if (strcmp(prop, "WindowId") == 0) {
    append_variant_uint32(it, 0);
  } else if (strcmp(prop, "IconName") == 0) {
    append_variant_string(it, "");
  } else if (strcmp(prop, "IconPixmap") == 0) {
    DBusMessageIter v;
    g_tray.iter_open_container(it, DBUS_TYPE_VARIANT, "a(iiay)", &v);
    append_icon_pixmap_array(&v);
    g_tray.iter_close_container(it, &v);
  } else if (strcmp(prop, "OverlayIconName") == 0 || strcmp(prop, "AttentionIconName") == 0 ||
             strcmp(prop, "AttentionMovieName") == 0) {
    append_variant_string(it, "");
  } else if (strcmp(prop, "OverlayIconPixmap") == 0 || strcmp(prop, "AttentionIconPixmap") == 0) {
    DBusMessageIter v, arr;
    g_tray.iter_open_container(it, DBUS_TYPE_VARIANT, "a(iiay)", &v);
    g_tray.iter_open_container(&v, DBUS_TYPE_ARRAY, "(iiay)", &arr);
    g_tray.iter_close_container(&v, &arr);
    g_tray.iter_close_container(it, &v);
  } else if (strcmp(prop, "ToolTip") == 0) {
    DBusMessageIter v, st, arr;
    g_tray.iter_open_container(it, DBUS_TYPE_VARIANT, "(sa(iiay)ss)", &v);
    g_tray.iter_open_container(&v, DBUS_TYPE_STRUCT, NULL, &st);
    const char *empty = "";
    const char *t1 = g_tray.title;
    const char *t2 = g_tray.tooltip;
    g_tray.iter_append_basic(&st, DBUS_TYPE_STRING, &empty);
    g_tray.iter_open_container(&st, DBUS_TYPE_ARRAY, "(iiay)", &arr);
    g_tray.iter_close_container(&st, &arr);
    g_tray.iter_append_basic(&st, DBUS_TYPE_STRING, &t1);
    g_tray.iter_append_basic(&st, DBUS_TYPE_STRING, &t2);
    g_tray.iter_close_container(&v, &st);
    g_tray.iter_close_container(it, &v);
  } else if (strcmp(prop, "ItemIsMenu") == 0) {
    append_variant_bool(it, 0);
  } else if (strcmp(prop, "Menu") == 0) {
    append_variant_objpath(it, "/MenuBar");
  } else {
    append_variant_string(it, "");
  }
}

static DBusHandlerResult handle_sni_msg(DBusConnection *conn, DBusMessage *msg, void *data) {
  (void)data;
  if (g_tray.msg_is_method_call(msg, "org.freedesktop.DBus.Properties", "Get")) {
    DBusMessageIter args;
    const char *iface = "", *prop = "";
    if (g_tray.iter_init(msg, &args) && g_tray.iter_get_arg_type(&args) == DBUS_TYPE_STRING) {
      g_tray.iter_get_basic(&args, &iface);
      if (g_tray.iter_next(&args) && g_tray.iter_get_arg_type(&args) == DBUS_TYPE_STRING) {
        g_tray.iter_get_basic(&args, &prop);
      }
    }
    (void)iface;
    DBusMessage *rep = g_tray.msg_new_method_return(msg);
    DBusMessageIter out;
    g_tray.iter_init_append(rep, &out);
    append_sni_property_value(&out, prop);
    g_tray.conn_send(conn, rep, NULL);
    g_tray.msg_unref(rep);
    return DBUS_HANDLER_RESULT_HANDLED;
  }

  if (g_tray.msg_is_method_call(msg, "org.freedesktop.DBus.Properties", "GetAll")) {
    static const char *props[] = {"Category", "Id",         "Title",   "Status",     "WindowId",
                                  "IconName", "IconPixmap", "ToolTip", "ItemIsMenu", "Menu"};
    DBusMessage *rep = g_tray.msg_new_method_return(msg);
    DBusMessageIter out, arr;
    g_tray.iter_init_append(rep, &out);
    g_tray.iter_open_container(&out, DBUS_TYPE_ARRAY, "{sv}", &arr);
    for (size_t i = 0; i < sizeof(props) / sizeof(props[0]); i++) {
      DBusMessageIter ent;
      g_tray.iter_open_container(&arr, DBUS_TYPE_DICT_ENTRY, NULL, &ent);
      g_tray.iter_append_basic(&ent, DBUS_TYPE_STRING, &props[i]);
      append_sni_property_value(&ent, props[i]);
      g_tray.iter_close_container(&arr, &ent);
    }
    g_tray.iter_close_container(&out, &arr);
    g_tray.conn_send(conn, rep, NULL);
    g_tray.msg_unref(rep);
    return DBUS_HANDLER_RESULT_HANDLED;
  }

  if (g_tray.msg_is_method_call(msg, "org.kde.StatusNotifierItem", "Activate")) {
    push_evt(TRAY_EVT_ACTIVATE);
    DBusMessage *rep = g_tray.msg_new_method_return(msg);
    g_tray.conn_send(conn, rep, NULL);
    g_tray.msg_unref(rep);
    return DBUS_HANDLER_RESULT_HANDLED;
  }

  if (g_tray.msg_is_method_call(msg, "org.kde.StatusNotifierItem", "SecondaryActivate") ||
      g_tray.msg_is_method_call(msg, "org.kde.StatusNotifierItem", "ContextMenu") ||
      g_tray.msg_is_method_call(msg, "org.kde.StatusNotifierItem", "Scroll")) {
    DBusMessage *rep = g_tray.msg_new_method_return(msg);
    g_tray.conn_send(conn, rep, NULL);
    g_tray.msg_unref(rep);
    return DBUS_HANDLER_RESULT_HANDLED;
  }

  if (g_tray.msg_is_method_call(msg, "org.freedesktop.DBus.Introspectable", "Introspect")) {
    const char *xml =
        "<!DOCTYPE node PUBLIC \"-//freedesktop//DTD D-BUS Object Introspection 1.0//EN\" "
        "\"http://www.freedesktop.org/standards/dbus/1.0/introspect.dtd\">"
        "<node><interface name=\"org.kde.StatusNotifierItem\">"
        "<method name=\"Activate\"><arg type=\"i\" direction=\"in\"/><arg type=\"i\" "
        "direction=\"in\"/></method>"
        "<property name=\"Category\" type=\"s\" access=\"read\"/>"
        "<property name=\"Id\" type=\"s\" access=\"read\"/>"
        "<property name=\"Title\" type=\"s\" access=\"read\"/>"
        "<property name=\"Status\" type=\"s\" access=\"read\"/>"
        "<property name=\"IconPixmap\" type=\"a(iiay)\" access=\"read\"/>"
        "<property name=\"Menu\" type=\"o\" access=\"read\"/>"
        "</interface></node>";
    DBusMessage *rep = g_tray.msg_new_method_return(msg);
    DBusMessageIter out;
    g_tray.iter_init_append(rep, &out);
    g_tray.iter_append_basic(&out, DBUS_TYPE_STRING, &xml);
    g_tray.conn_send(conn, rep, NULL);
    g_tray.msg_unref(rep);
    return DBUS_HANDLER_RESULT_HANDLED;
  }
  return DBUS_HANDLER_RESULT_NOT_YET_HANDLED;
}

static void append_menu_kv_str(DBusMessageIter *dict, const char *k, const char *v) {
  DBusMessageIter ent;
  g_tray.iter_open_container(dict, DBUS_TYPE_DICT_ENTRY, NULL, &ent);
  g_tray.iter_append_basic(&ent, DBUS_TYPE_STRING, &k);
  append_variant_string(&ent, v);
  g_tray.iter_close_container(dict, &ent);
}

static void append_menu_child(DBusMessageIter *arr, dbus_int32_t id, const char *label,
                              int is_sep) {
  DBusMessageIter v, st, props, ch;
  g_tray.iter_open_container(arr, DBUS_TYPE_VARIANT, "(ia{sv}av)", &v);
  g_tray.iter_open_container(&v, DBUS_TYPE_STRUCT, NULL, &st);
  g_tray.iter_append_basic(&st, DBUS_TYPE_INT32, &id);
  g_tray.iter_open_container(&st, DBUS_TYPE_ARRAY, "{sv}", &props);
  if (is_sep) {
    append_menu_kv_str(&props, "type", "separator");
  } else {
    append_menu_kv_str(&props, "label", label);
  }
  g_tray.iter_close_container(&st, &props);
  g_tray.iter_open_container(&st, DBUS_TYPE_ARRAY, "v", &ch);
  g_tray.iter_close_container(&st, &ch);
  g_tray.iter_close_container(&v, &st);
  g_tray.iter_close_container(arr, &v);
}

static DBusHandlerResult handle_menu_msg(DBusConnection *conn, DBusMessage *msg, void *data) {
  (void)data;
  if (g_tray.msg_is_method_call(msg, "com.canonical.dbusmenu", "GetLayout")) {
    DBusMessage *rep = g_tray.msg_new_method_return(msg);
    DBusMessageIter out, root, props, ch;
    dbus_uint32_t rev = 1;
    dbus_int32_t root_id = 0;
    g_tray.iter_init_append(rep, &out);
    g_tray.iter_append_basic(&out, DBUS_TYPE_UINT32, &rev);
    g_tray.iter_open_container(&out, DBUS_TYPE_STRUCT, NULL, &root);
    g_tray.iter_append_basic(&root, DBUS_TYPE_INT32, &root_id);
    g_tray.iter_open_container(&root, DBUS_TYPE_ARRAY, "{sv}", &props);
    append_menu_kv_str(&props, "children-display", "submenu");
    g_tray.iter_close_container(&root, &props);
    g_tray.iter_open_container(&root, DBUS_TYPE_ARRAY, "v", &ch);
    append_menu_child(&ch, 1, "Command Palette (Ctrl+K)", 0);
    append_menu_child(&ch, 2, "Toggle Dark / Light Theme", 0);
    append_menu_child(&ch, 3, "Send Test Toast", 0);
    append_menu_child(&ch, 4, "", 1);
    append_menu_child(&ch, 5, "Quit", 0);
    g_tray.iter_close_container(&root, &ch);
    g_tray.iter_close_container(&out, &root);
    g_tray.conn_send(conn, rep, NULL);
    g_tray.msg_unref(rep);
    return DBUS_HANDLER_RESULT_HANDLED;
  }

  if (g_tray.msg_is_method_call(msg, "com.canonical.dbusmenu", "Event")) {
    DBusMessageIter args;
    dbus_int32_t id = 0;
    const char *ev = "";
    if (g_tray.iter_init(msg, &args) && g_tray.iter_get_arg_type(&args) == DBUS_TYPE_INT32) {
      g_tray.iter_get_basic(&args, &id);
      if (g_tray.iter_next(&args) && g_tray.iter_get_arg_type(&args) == DBUS_TYPE_STRING) {
        g_tray.iter_get_basic(&args, &ev);
      }
    }
    if (strcmp(ev, "clicked") == 0) {
      if (id == 1)
        push_evt(TRAY_EVT_PALETTE);
      else if (id == 2)
        push_evt(TRAY_EVT_THEME);
      else if (id == 3)
        push_evt(TRAY_EVT_TOAST);
      else if (id == 5)
        push_evt(TRAY_EVT_QUIT);
    }
    DBusMessage *rep = g_tray.msg_new_method_return(msg);
    g_tray.conn_send(conn, rep, NULL);
    g_tray.msg_unref(rep);
    return DBUS_HANDLER_RESULT_HANDLED;
  }

  if (g_tray.msg_is_method_call(msg, "com.canonical.dbusmenu", "AboutToShow")) {
    DBusMessage *rep = g_tray.msg_new_method_return(msg);
    DBusMessageIter out;
    dbus_bool_t need = 0;
    g_tray.iter_init_append(rep, &out);
    g_tray.iter_append_basic(&out, DBUS_TYPE_BOOLEAN, &need);
    g_tray.conn_send(conn, rep, NULL);
    g_tray.msg_unref(rep);
    return DBUS_HANDLER_RESULT_HANDLED;
  }

  if (g_tray.msg_is_method_call(msg, "org.freedesktop.DBus.Properties", "Get")) {
    DBusMessage *rep = g_tray.msg_new_method_return(msg);
    DBusMessageIter out;
    g_tray.iter_init_append(rep, &out);
    append_variant_uint32(&out, 3);
    g_tray.conn_send(conn, rep, NULL);
    g_tray.msg_unref(rep);
    return DBUS_HANDLER_RESULT_HANDLED;
  }

  return DBUS_HANDLER_RESULT_NOT_YET_HANDLED;
}

static DBusObjectPathVTable g_sni_vtable = {NULL, handle_sni_msg, NULL, NULL, NULL, NULL};
static DBusObjectPathVTable g_menu_vtable = {NULL, handle_menu_msg, NULL, NULL, NULL, NULL};

int tray_linux_init(const char *app_id, const char *title, const char *tooltip) {
  memset(&g_tray, 0, sizeof(g_tray));
  snprintf(g_tray.app_id, sizeof(g_tray.app_id), "%s", app_id ? app_id : "ui_engine");
  snprintf(g_tray.title, sizeof(g_tray.title), "%s", title ? title : "UI Engine");
  snprintf(g_tray.tooltip, sizeof(g_tray.tooltip), "%s", tooltip ? tooltip : "Native UI Engine");
  generate_tray_icon(g_tray.icon_argb);

  g_tray.lib = dlopen("libdbus-1.so.3", RTLD_LAZY | RTLD_LOCAL);
  if (!g_tray.lib) {
    snprintf(g_tray.status_msg, sizeof(g_tray.status_msg), "unavailable (no libdbus-1.so.3)");
    return 0;
  }

  g_tray.error_init = dlsym(g_tray.lib, "dbus_error_init");
  g_tray.error_free = dlsym(g_tray.lib, "dbus_error_free");
  g_tray.error_is_set = dlsym(g_tray.lib, "dbus_error_is_set");
  g_tray.bus_get = dlsym(g_tray.lib, "dbus_bus_get");
  {
    uint32_t (*p_ti)(void) = (uint32_t (*)(void))dlsym(g_tray.lib, "dbus_threads_init_default");
    if (p_ti)
      p_ti();
  }
  g_tray.bus_request_name = dlsym(g_tray.lib, "dbus_bus_request_name");
  g_tray.conn_register_obj = dlsym(g_tray.lib, "dbus_connection_register_object_path");
  g_tray.conn_unregister_obj = dlsym(g_tray.lib, "dbus_connection_unregister_object_path");
  g_tray.conn_read_write_dispatch = dlsym(g_tray.lib, "dbus_connection_read_write_dispatch");
  g_tray.conn_send = dlsym(g_tray.lib, "dbus_connection_send");
  g_tray.conn_flush = dlsym(g_tray.lib, "dbus_connection_flush");
  g_tray.msg_new_method_call = dlsym(g_tray.lib, "dbus_message_new_method_call");
  g_tray.msg_new_method_return = dlsym(g_tray.lib, "dbus_message_new_method_return");
  g_tray.msg_new_error = dlsym(g_tray.lib, "dbus_message_new_error");
  g_tray.msg_unref = dlsym(g_tray.lib, "dbus_message_unref");
  g_tray.msg_is_method_call = dlsym(g_tray.lib, "dbus_message_is_method_call");
  g_tray.iter_init = dlsym(g_tray.lib, "dbus_message_iter_init");
  g_tray.iter_get_arg_type = dlsym(g_tray.lib, "dbus_message_iter_get_arg_type");
  g_tray.iter_get_basic = dlsym(g_tray.lib, "dbus_message_iter_get_basic");
  g_tray.iter_next = dlsym(g_tray.lib, "dbus_message_iter_next");
  g_tray.iter_init_append = dlsym(g_tray.lib, "dbus_message_iter_init_append");
  g_tray.iter_append_basic = dlsym(g_tray.lib, "dbus_message_iter_append_basic");
  g_tray.iter_open_container = dlsym(g_tray.lib, "dbus_message_iter_open_container");
  g_tray.iter_close_container = dlsym(g_tray.lib, "dbus_message_iter_close_container");
  g_tray.iter_append_fixed_array = dlsym(g_tray.lib, "dbus_message_iter_append_fixed_array");

  if (!g_tray.bus_get || !g_tray.conn_register_obj || !g_tray.conn_read_write_dispatch) {
    snprintf(g_tray.status_msg, sizeof(g_tray.status_msg), "unavailable (dbus symbols missing)");
    return 0;
  }

  DBusError err;
  g_tray.error_init(&err);
  g_tray.conn = g_tray.bus_get(DBUS_BUS_SESSION, &err);
  if (!g_tray.conn || g_tray.error_is_set(&err)) {
    g_tray.error_free(&err);
    snprintf(g_tray.status_msg, sizeof(g_tray.status_msg), "inactive (no session bus)");
    return 0;
  }

  snprintf(g_tray.bus_name, sizeof(g_tray.bus_name), "org.kde.StatusNotifierItem-%d-1",
           (int)getpid());
  g_tray.bus_request_name(g_tray.conn, g_tray.bus_name, 0, &err);
  if (g_tray.error_is_set(&err)) {
    g_tray.error_free(&err);
  }

  g_tray.conn_register_obj(g_tray.conn, "/StatusNotifierItem", &g_sni_vtable, NULL);
  g_tray.conn_register_obj(g_tray.conn, "/MenuBar", &g_menu_vtable, NULL);

  /* Non-blocking registration with org.kde.StatusNotifierWatcher */
  DBusMessage *reg =
      g_tray.msg_new_method_call("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher",
                                 "org.kde.StatusNotifierWatcher", "RegisterStatusNotifierItem");
  if (reg) {
    DBusMessageIter it;
    const char *bname = g_tray.bus_name;
    g_tray.iter_init_append(reg, &it);
    g_tray.iter_append_basic(&it, DBUS_TYPE_STRING, &bname);
    g_tray.conn_send(g_tray.conn, reg, NULL);
    g_tray.msg_unref(reg);
    g_tray.conn_flush(g_tray.conn);
  }

  g_tray.active = 1;
  snprintf(g_tray.status_msg, sizeof(g_tray.status_msg), "SNI active (%s)", g_tray.bus_name);
  return 1;
}

void tray_linux_shutdown(void) {
  if (g_tray.conn && g_tray.conn_unregister_obj) {
    g_tray.conn_unregister_obj(g_tray.conn, "/StatusNotifierItem");
    g_tray.conn_unregister_obj(g_tray.conn, "/MenuBar");
    if (g_tray.conn_flush)
      g_tray.conn_flush(g_tray.conn);
  }
  g_tray.active = 0;
}

int tray_linux_is_active(void) { return g_tray.active; }

int tray_linux_poll_event(void) {
  if (!g_tray.active || !g_tray.conn)
    return TRAY_EVT_NONE;
  /* Non-blocking dispatch (0 ms timeout) */
  for (int i = 0; i < 4; i++) {
    g_tray.conn_read_write_dispatch(g_tray.conn, 0);
  }
  if (g_tray.evt_tail != g_tray.evt_head) {
    int ev = g_tray.evt_q[g_tray.evt_tail];
    g_tray.evt_tail = (g_tray.evt_tail + 1) & 15;
    return ev;
  }
  return TRAY_EVT_NONE;
}

const char *tray_linux_status(void) {
  return g_tray.status_msg[0] ? g_tray.status_msg : "disabled";
}

/* Go -> DBus: dynamically update Tray tooltip/title and emit StatusNotifierItem signals */
void tray_set_tooltip(const char *title, const char *subtitle) {
  if (!g_tray.active || !g_tray.conn)
    return;
  if (title && title[0])
    snprintf(g_tray.title, sizeof(g_tray.title), "%s", title);
  if (subtitle)
    snprintf(g_tray.tooltip, sizeof(g_tray.tooltip), "%s", subtitle);
  DBusMessage *(*p_sig)(const char *, const char *, const char *) =
      (DBusMessage * (*)(const char *, const char *, const char *))
          dlsym(g_tray.lib, "dbus_message_new_signal");
  if (!p_sig)
    return;
  DBusMessage *s1 = p_sig("/StatusNotifierItem", "org.kde.StatusNotifierItem", "NewToolTip");
  if (s1) {
    g_tray.conn_send(g_tray.conn, s1, NULL);
    g_tray.msg_unref(s1);
  }
  DBusMessage *s2 = p_sig("/StatusNotifierItem", "org.kde.StatusNotifierItem", "NewTitle");
  if (s2) {
    g_tray.conn_send(g_tray.conn, s2, NULL);
    g_tray.msg_unref(s2);
  }
  if (g_tray.conn_flush)
    g_tray.conn_flush(g_tray.conn);
}

void tray_set_status(const char *status) {
  if (!g_tray.active || !g_tray.conn || !status)
    return;
  DBusMessage *(*p_sig)(const char *, const char *, const char *) =
      (DBusMessage * (*)(const char *, const char *, const char *))
          dlsym(g_tray.lib, "dbus_message_new_signal");
  if (!p_sig)
    return;
  DBusMessage *sig = p_sig("/StatusNotifierItem", "org.kde.StatusNotifierItem", "NewStatus");
  if (!sig)
    return;
  DBusMessageIter it;
  g_tray.iter_init_append(sig, &it);
  g_tray.iter_append_basic(&it, DBUS_TYPE_STRING, &status);
  g_tray.conn_send(g_tray.conn, sig, NULL);
  g_tray.msg_unref(sig);
  if (g_tray.conn_flush)
    g_tray.conn_flush(g_tray.conn);
}

#endif /* __linux__ && !__ANDROID__ */
