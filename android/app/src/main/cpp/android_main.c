#include <android/configuration.h>
#include <android/input.h>
#include <android/keycodes.h>
#include <android/log.h>
#include <android/native_window.h>
#include <android_native_app_glue.h>
#include <jni.h>
#include <math.h>
#include <pthread.h>
#include <stdint.h>
#include <string.h>
#include <time.h>

#define LOGI(...) __android_log_print(ANDROID_LOG_INFO, "tiven", __VA_ARGS__)

extern int TivenAndroidAttach(void *nativeWindow, float density, int threads);
extern void TivenAndroidTouch(int action, float px, float py, int scrollDelta);
extern void TivenAndroidKey(int keyCode, uint32_t ch);
extern void TivenAndroidTextUTF8(const char *utf8, int length);
extern void TivenAndroidInsets(int topPx, int bottomPx, int imePx);
extern int TivenAndroidStep(float dtSec);
extern void TivenAndroidDetach(void);

/* Thread-safe UI-thread to native-thread IME and insets bridge */
static pthread_mutex_t g_ime_mu = PTHREAD_MUTEX_INITIALIZER;
static char g_utf8_q[512];
static int g_utf8_len = 0;
static int g_del_count = 0;
static int g_key_q[16];
static int g_key_len = 0;
static int g_insets_dirty = 0;
static int g_inset_top = 0, g_inset_bot = 0, g_inset_ime = 0;

JNIEXPORT void JNICALL Java_dev_tiven_app_TivenActivity_nativeOnTextUTF8(JNIEnv *env, jclass cls,
                                                                         jbyteArray arr) {
  (void)cls;
  if (!arr)
    return;
  jsize n = (*env)->GetArrayLength(env, arr);
  if (n <= 0)
    return;
  jbyte *ptr = (*env)->GetByteArrayElements(env, arr, NULL);
  if (!ptr)
    return;
  pthread_mutex_lock(&g_ime_mu);
  int avail = (int)sizeof(g_utf8_q) - g_utf8_len;
  if (avail > 0) {
    int cp = (n < avail) ? (int)n : avail;
    memcpy(g_utf8_q + g_utf8_len, ptr, (size_t)cp);
    g_utf8_len += cp;
  }
  pthread_mutex_unlock(&g_ime_mu);
  (*env)->ReleaseByteArrayElements(env, arr, ptr, JNI_ABORT);
}

JNIEXPORT void JNICALL Java_dev_tiven_app_TivenActivity_nativeOnDelete(JNIEnv *env, jclass cls,
                                                                       jint count) {
  (void)env;
  (void)cls;
  if (count <= 0)
    return;
  pthread_mutex_lock(&g_ime_mu);
  g_del_count += (int)count;
  pthread_mutex_unlock(&g_ime_mu);
}

JNIEXPORT void JNICALL Java_dev_tiven_app_TivenActivity_nativeOnKey(JNIEnv *env, jclass cls,
                                                                    jint keyCode) {
  (void)env;
  (void)cls;
  if (keyCode == 0)
    return;
  pthread_mutex_lock(&g_ime_mu);
  if (g_key_len < 16)
    g_key_q[g_key_len++] = (int)keyCode;
  pthread_mutex_unlock(&g_ime_mu);
}

JNIEXPORT void JNICALL Java_dev_tiven_app_TivenActivity_nativeOnInsetsChanged(
    JNIEnv *env, jclass cls, jint topPx, jint bottomPx, jint imePx) {
  (void)env;
  (void)cls;
  pthread_mutex_lock(&g_ime_mu);
  g_inset_top = (int)topPx;
  g_inset_bot = (int)bottomPx;
  g_inset_ime = (int)imePx;
  g_insets_dirty = 1;
  pthread_mutex_unlock(&g_ime_mu);
}

static void drain_ime_events(void) {
  char utf8_local[512];
  int utf8_n = 0;
  int del_n = 0;
  int keys_local[16];
  int keys_n = 0;
  int ins_dirty = 0, it = 0, ib = 0, ii = 0;

  pthread_mutex_lock(&g_ime_mu);
  if (g_utf8_len > 0) {
    utf8_n = g_utf8_len;
    memcpy(utf8_local, g_utf8_q, (size_t)utf8_n);
    g_utf8_len = 0;
  }
  if (g_del_count > 0) {
    del_n = g_del_count;
    g_del_count = 0;
  }
  if (g_key_len > 0) {
    keys_n = g_key_len;
    memcpy(keys_local, g_key_q, (size_t)keys_n * sizeof(int));
    g_key_len = 0;
  }
  if (g_insets_dirty) {
    ins_dirty = 1;
    it = g_inset_top;
    ib = g_inset_bot;
    ii = g_inset_ime;
    g_insets_dirty = 0;
  }
  pthread_mutex_unlock(&g_ime_mu);

  if (ins_dirty)
    TivenAndroidInsets(it, ib, ii);
  if (del_n > 0) {
    /* Emit one backspace per frame-slot (or up to 16) */
    if (del_n > 16)
      del_n = 16;
    for (int i = 0; i < del_n; i++)
      TivenAndroidKey(8, 0);
  }
  if (utf8_n > 0)
    TivenAndroidTextUTF8(utf8_local, utf8_n);
  for (int i = 0; i < keys_n; i++)
    TivenAndroidKey(keys_local[i], 0);
}

typedef struct {
  int window_ready;
  float density;
  int touch_active;
  int is_scrolling;
  int is_hdrag;
  float down_x, down_y;
  float last_x, last_y;
  double last_move_sec;
  float vel_y;
  float scroll_accum;
} AppState;

static double mono_sec(void) {
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return (double)ts.tv_sec + (double)ts.tv_nsec * 1e-9;
}

static void toggle_soft_keyboard(struct android_app *app, int show) {
  if (!app || !app->activity || !app->activity->vm)
    return;
  JavaVM *vm = app->activity->vm;
  JNIEnv *env = NULL;
  int did_attach = 0;
  if ((*vm)->GetEnv(vm, (void **)&env, JNI_VERSION_1_6) == JNI_EDETACHED) {
    if ((*vm)->AttachCurrentThread(vm, &env, NULL) != JNI_OK || !env)
      return;
    did_attach = 1;
  }
  if (!env)
    return;

  jobject act = app->activity->clazz;
  jclass actCls = (*env)->GetObjectClass(env, act);

  /* Preferred path: TivenActivity.setKeyboardVisible(boolean) */
  jmethodID setKb = (*env)->GetMethodID(env, actCls, "setKeyboardVisible", "(Z)V");
  if (setKb) {
    (*env)->CallVoidMethod(env, act, setKb, show ? JNI_TRUE : JNI_FALSE);
  } else {
    /* Fallback for pure NativeActivity (no classes.dex) */
    if ((*env)->ExceptionCheck(env))
      (*env)->ExceptionClear(env);
    jclass ctxCls = (*env)->FindClass(env, "android/content/Context");
    jfieldID imsField =
        (*env)->GetStaticFieldID(env, ctxCls, "INPUT_METHOD_SERVICE", "Ljava/lang/String;");
    jobject imsName = (*env)->GetStaticObjectField(env, ctxCls, imsField);
    jmethodID getSysSvc = (*env)->GetMethodID(env, actCls, "getSystemService",
                                              "(Ljava/lang/String;)Ljava/lang/Object;");
    jobject imm = (*env)->CallObjectMethod(env, act, getSysSvc, imsName);

    jmethodID getWin = (*env)->GetMethodID(env, actCls, "getWindow", "()Landroid/view/Window;");
    jobject win = (*env)->CallObjectMethod(env, act, getWin);
    jclass winCls = (*env)->GetObjectClass(env, win);
    jmethodID getDecor = (*env)->GetMethodID(env, winCls, "getDecorView", "()Landroid/view/View;");
    jobject view = (*env)->CallObjectMethod(env, win, getDecor);

    if (imm && view) {
      jclass immCls = (*env)->GetObjectClass(env, imm);
      if (show) {
        jmethodID showM =
            (*env)->GetMethodID(env, immCls, "showSoftInput", "(Landroid/view/View;I)Z");
        (*env)->CallBooleanMethod(env, imm, showM, view, (jint)1);
      } else {
        jclass viewCls = (*env)->GetObjectClass(env, view);
        jmethodID getTok =
            (*env)->GetMethodID(env, viewCls, "getWindowToken", "()Landroid/os/IBinder;");
        jobject tok = (*env)->CallObjectMethod(env, view, getTok);
        jmethodID hideM =
            (*env)->GetMethodID(env, immCls, "hideSoftInputFromWindow", "(Landroid/os/IBinder;I)Z");
        (*env)->CallBooleanMethod(env, imm, hideM, tok, (jint)0);
      }
    }
  }
  if ((*env)->ExceptionCheck(env))
    (*env)->ExceptionClear(env);
  if (did_attach)
    (*vm)->DetachCurrentThread(vm);
}

static uint32_t android_keycode_to_ascii(int32_t kc, int32_t meta) {
  int shift = (meta & AMETA_SHIFT_ON) != 0;
  if (kc >= AKEYCODE_A && kc <= AKEYCODE_Z)
    return (uint32_t)((shift ? 'A' : 'a') + (kc - AKEYCODE_A));
  if (kc >= AKEYCODE_0 && kc <= AKEYCODE_9)
    return (uint32_t)('0' + (kc - AKEYCODE_0));
  switch (kc) {
  case AKEYCODE_SPACE:
    return ' ';
  case AKEYCODE_MINUS:
    return shift ? '_' : '-';
  case AKEYCODE_PERIOD:
    return '.';
  case AKEYCODE_COMMA:
    return ',';
  case AKEYCODE_SLASH:
    return '/';
  case AKEYCODE_AT:
    return '@';
  default:
    return 0;
  }
}

static void handle_cmd(struct android_app *app, int32_t cmd) {
  AppState *st = (AppState *)app->userData;
  switch (cmd) {
  case APP_CMD_INIT_WINDOW:
    if (app->window != NULL) {
      int32_t dpi = AConfiguration_getDensity(app->config);
      float density = (dpi > 0 && dpi < 2000) ? ((float)dpi / 160.0f) : 2.0f;
      st->density = density;
      st->window_ready = TivenAndroidAttach((void *)app->window, density, 4);
      LOGI("ANativeWindow attached (density=%.2f, ready=%d)", density, st->window_ready);
    }
    break;
  case APP_CMD_TERM_WINDOW:
    st->window_ready = 0;
    st->vel_y = 0.0f;
    TivenAndroidDetach();
    break;
  default:
    break;
  }
}

static int32_t handle_input(struct android_app *app, AInputEvent *ev) {
  AppState *st = (AppState *)app->userData;
  int32_t type = AInputEvent_getType(ev);
  if (type == AINPUT_EVENT_TYPE_KEY) {
    if (AKeyEvent_getAction(ev) == AKEY_EVENT_ACTION_DOWN) {
      int32_t kc = AKeyEvent_getKeyCode(ev);
      if (kc == AKEYCODE_BACK) {
        TivenAndroidKey(27, 0); /* UI_KEY_ESC: dismiss overlays/keyboard */
        return 1;
      }
      if (kc == AKEYCODE_DEL) {
        TivenAndroidKey(8, 0);
        return 1;
      }
      if (kc == AKEYCODE_ENTER) {
        TivenAndroidKey(13, 0);
        return 1;
      }
      uint32_t ch = android_keycode_to_ascii(kc, AKeyEvent_getMetaState(ev));
      if (ch != 0) {
        TivenAndroidKey(0, ch);
        return 1;
      }
    }
    return 0;
  }
  if (type == AINPUT_EVENT_TYPE_MOTION) {
    int32_t action = AMotionEvent_getAction(ev) & AMOTION_EVENT_ACTION_MASK;
    float x = AMotionEvent_getX(ev, 0);
    float y = AMotionEvent_getY(ev, 0);
    double now = mono_sec();
    float slop = (st->density > 0.5f ? st->density : 2.0f) * 8.0f;

    if (action == AMOTION_EVENT_ACTION_DOWN) {
      st->touch_active = 1;
      st->is_scrolling = 0;
      st->is_hdrag = 0;
      st->down_x = st->last_x = x;
      st->down_y = st->last_y = y;
      st->last_move_sec = now;
      st->vel_y = 0.0f;
      st->scroll_accum = 0.0f;
      TivenAndroidTouch(0, x, y, 0);
    } else if (action == AMOTION_EVENT_ACTION_MOVE) {
      float dy = y - st->last_y;
      float total_dx = fabsf(x - st->down_x);
      float total_dy = fabsf(y - st->down_y);
      /* 2:1 horizontal lock so sliders/knobs/canvas drags aren't hijacked by vertical scroll */
      if (!st->is_scrolling && !st->is_hdrag) {
        if (total_dx > slop && total_dx > 1.8f * total_dy) {
          st->is_hdrag = 1;
        } else if (total_dy > slop && total_dy > total_dx) {
          st->is_scrolling = 1;
          TivenAndroidTouch(3, x, y, 0);
        }
      }
      if (st->is_scrolling && fabsf(dy) > 0.1f) {
        double dt = now - st->last_move_sec;
        if (dt > 0.001 && dt < 0.15) {
          float inst_v = dy / (float)dt;
          st->vel_y = st->vel_y * 0.55f + inst_v * 0.45f;
        }
        st->scroll_accum += dy / 22.0f;
        int ticks = (int)st->scroll_accum;
        if (ticks != 0) {
          st->scroll_accum -= (float)ticks;
          TivenAndroidTouch(8, x, y, ticks);
        }
      } else {
        TivenAndroidTouch(2, x, y, 0);
      }
      st->last_x = x;
      st->last_y = y;
      st->last_move_sec = now;
    } else if (action == AMOTION_EVENT_ACTION_UP || action == AMOTION_EVENT_ACTION_CANCEL) {
      st->touch_active = 0;
      if (st->is_scrolling || action == AMOTION_EVENT_ACTION_CANCEL) {
        TivenAndroidTouch(3, x, y, 0);
      } else {
        TivenAndroidTouch(1, x, y, 0);
      }
      st->is_scrolling = 0;
      st->is_hdrag = 0;
    }
    return 1;
  }
  return 0;
}

void android_main(struct android_app *app) {
  AppState st = {0};
  st.density = 2.0f;
  app->userData = &st;
  app->onAppCmd = handle_cmd;
  app->onInputEvent = handle_input;

  double prev = mono_sec();
  while (!app->destroyRequested) {
    int events = 0;
    struct android_poll_source *source = NULL;
    int timeout_ms = st.window_ready ? 0 : -1;
    while (ALooper_pollOnce(timeout_ms, NULL, &events, (void **)&source) >= 0) {
      if (source != NULL)
        source->process(app, source);
      if (app->destroyRequested)
        break;
      timeout_ms = 0;
    }
    if (st.window_ready && !app->destroyRequested) {
      double now = mono_sec();
      float dt = (float)(now - prev);
      if (dt > 0.05f)
        dt = 0.05f;
      prev = now;

      drain_ime_events();

      if (!st.touch_active && fabsf(st.vel_y) > 25.0f) {
        st.scroll_accum += (st.vel_y * dt) / 22.0f;
        int ticks = (int)st.scroll_accum;
        if (ticks != 0) {
          st.scroll_accum -= (float)ticks;
          TivenAndroidTouch(8, st.last_x, st.last_y, ticks);
        }
        st.vel_y *= expf(-5.5f * dt);
        if (fabsf(st.vel_y) <= 25.0f)
          st.vel_y = 0.0f;
      }

      int kb_req = TivenAndroidStep(dt);
      if (kb_req == 1)
        toggle_soft_keyboard(app, 1);
      else if (kb_req == 2)
        toggle_soft_keyboard(app, 0);
    }
  }
  TivenAndroidDetach();
}
