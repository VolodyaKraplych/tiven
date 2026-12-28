package dev.tiven.app;

import android.app.NativeActivity;
import android.content.Context;
import android.graphics.Insets;
import android.graphics.Rect;
import android.os.Build;
import android.os.Bundle;
import android.text.InputType;
import android.view.KeyEvent;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.inputmethod.BaseInputConnection;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputConnection;
import android.view.inputmethod.InputMethodManager;
import android.widget.FrameLayout;
import java.nio.charset.StandardCharsets;

public class TivenActivity extends NativeActivity {
    static {
        System.loadLibrary("tiven_go");
        System.loadLibrary("tiven_jni");
    }

    private InputProxyView inputProxy;

    private static native void nativeOnTextUTF8(byte[] utf8);
    private static native void nativeOnDelete(int count);
    private static native void nativeOnKey(int keyCode);
    private static native void nativeOnInsetsChanged(int topPx, int bottomPx, int imePx);

    private class InputProxyView extends View {
        private int composingCount = 0;

        InputProxyView(Context ctx) {
            super(ctx);
            setFocusable(true);
            setFocusableInTouchMode(true);
        }

        void resetComposing() {
            composingCount = 0;
        }

        @Override
        public boolean onCheckIsTextEditor() {
            return true;
        }

        @Override
        public InputConnection onCreateInputConnection(EditorInfo outAttrs) {
            outAttrs.inputType = InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS;
            outAttrs.imeOptions = EditorInfo.IME_FLAG_NO_EXTRACT_UI | EditorInfo.IME_ACTION_DONE;
            composingCount = 0;
            return new BaseInputConnection(this, false) {
                @Override
                public boolean commitText(CharSequence text, int newCursorPosition) {
                    if (composingCount > 0) {
                        nativeOnDelete(composingCount);
                        composingCount = 0;
                    }
                    if (text != null && text.length() > 0) {
                        byte[] bytes = text.toString().getBytes(StandardCharsets.UTF_8);
                        nativeOnTextUTF8(bytes);
                    }
                    return true;
                }

                @Override
                public boolean setComposingText(CharSequence text, int newCursorPosition) {
                    if (composingCount > 0) {
                        nativeOnDelete(composingCount);
                        composingCount = 0;
                    }
                    if (text != null && text.length() > 0) {
                        String s = text.toString();
                        composingCount = s.codePointCount(0, s.length());
                        nativeOnTextUTF8(s.getBytes(StandardCharsets.UTF_8));
                    }
                    return true;
                }

                @Override
                public boolean finishComposingText() {
                    composingCount = 0;
                    return true;
                }

                @Override
                public boolean deleteSurroundingText(int beforeLength, int afterLength) {
                    if (composingCount > 0) {
                        composingCount = Math.max(0, composingCount - beforeLength);
                    }
                    if (beforeLength > 0) {
                        nativeOnDelete(beforeLength);
                    }
                    return true;
                }

                @Override
                public boolean performEditorAction(int actionCode) {
                    composingCount = 0;
                    nativeOnKey(13);
                    return true;
                }

                @Override
                public boolean sendKeyEvent(KeyEvent event) {
                    if (event != null && event.getAction() == KeyEvent.ACTION_DOWN) {
                        int kc = event.getKeyCode();
                        if (kc == KeyEvent.KEYCODE_DEL) {
                            if (composingCount > 0) composingCount--;
                            nativeOnDelete(1);
                            return true;
                        }
                        if (kc == KeyEvent.KEYCODE_ENTER) {
                            composingCount = 0;
                            nativeOnKey(13);
                            return true;
                        }
                        if (kc == KeyEvent.KEYCODE_TAB) {
                            composingCount = 0;
                            nativeOnKey(9);
                            return true;
                        }
                        if (kc == KeyEvent.KEYCODE_ESCAPE) {
                            composingCount = 0;
                            nativeOnKey(27);
                            return true;
                        }
                    }
                    return super.sendKeyEvent(event);
                }
            };
        }
    }

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        inputProxy = new InputProxyView(this);
        addContentView(inputProxy, new FrameLayout.LayoutParams(1, 1));

        View decor = getWindow().getDecorView();
        decor.setOnApplyWindowInsetsListener((v, insets) -> {
            int topPx = 0;
            int bottomPx = 0;
            int imePx = 0;
            if (Build.VERSION.SDK_INT >= 30) {
                Insets sb = insets.getInsets(WindowInsets.Type.statusBars() | WindowInsets.Type.displayCutout());
                Insets nb = insets.getInsets(WindowInsets.Type.navigationBars());
                Insets ime = insets.getInsets(WindowInsets.Type.ime());
                topPx = sb.top;
                bottomPx = nb.bottom;
                imePx = ime.bottom;
            } else {
                Rect r = new Rect();
                v.getWindowVisibleDisplayFrame(r);
                int screenH = v.getRootView().getHeight();
                topPx = r.top;
                int diff = screenH - r.bottom;
                imePx = (diff > screenH * 0.15f) ? diff : 0;
            }
            nativeOnInsetsChanged(topPx, bottomPx, imePx);
            return insets;
        });
        decor.requestApplyInsets();
    }

    public void setKeyboardVisible(final boolean show) {
        runOnUiThread(() -> {
            if (inputProxy == null) return;
            InputMethodManager imm = (InputMethodManager) getSystemService(Context.INPUT_METHOD_SERVICE);
            if (show) {
                inputProxy.requestFocus();
                inputProxy.post(() -> {
                    if (Build.VERSION.SDK_INT >= 30) {
                        WindowInsetsController wic = getWindow().getInsetsController();
                        if (wic != null) {
                            wic.show(WindowInsets.Type.ime());
                        }
                    }
                    if (imm != null) {
                        imm.restartInput(inputProxy);
                        imm.showSoftInput(inputProxy, InputMethodManager.SHOW_IMPLICIT);
                    }
                });
            } else {
                inputProxy.resetComposing();
                if (Build.VERSION.SDK_INT >= 30) {
                    WindowInsetsController wic = getWindow().getInsetsController();
                    if (wic != null) {
                        wic.hide(WindowInsets.Type.ime());
                    }
                }
                if (imm != null) {
                    imm.hideSoftInputFromWindow(inputProxy.getWindowToken(), 0);
                }
                inputProxy.clearFocus();
            }
        });
    }
}
