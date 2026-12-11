package com.xrayprotect.app;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.SharedPreferences;
import android.os.Bundle;
import android.text.InputType;
import android.view.KeyEvent;
import android.view.inputmethod.EditorInfo;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.webkit.WebSettings;

/**
 * Xray-protect mobile: a lightweight WebView client for the Xray-protect
 * web panel. The address bar points at your panel server; the panel itself
 * provides the full management UI (and is also installable as a PWA).
 */
public class MainActivity extends Activity {
    private static final String PREFS = "xrayprotect";
    private static final String KEY_URL = "panel_url";

    private WebView web;
    private EditText bar;
    private SharedPreferences prefs;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        prefs = getSharedPreferences(PREFS, MODE_PRIVATE);

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);

        bar = new EditText(this);
        bar.setSingleLine(true);
        bar.setHint("http://192.168.1.10:2096");
        bar.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        bar.setImeOptions(EditorInfo.IME_ACTION_GO);
        bar.setOnEditorActionListener(new TextView.OnEditorActionListener() {
            @Override
            public boolean onEditorAction(TextView v, int actionId, KeyEvent event) {
                if (actionId == EditorInfo.IME_ACTION_GO) {
                    load(bar.getText().toString().trim());
                    return true;
                }
                return false;
            }
        });
        root.addView(bar, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT));

        web = new WebView(this);
        root.addView(web, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f));

        setContentView(root);

        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setUseWideViewPort(true);
        s.setLoadWithOverviewMode(true);
        web.setWebViewClient(new WebViewClient());

        String saved = prefs.getString(KEY_URL, "");
        if (saved.isEmpty()) {
            askUrl();
        } else {
            bar.setText(saved);
            web.loadUrl(saved);
        }
    }

    private void load(String url) {
        if (url.isEmpty()) {
            askUrl();
            return;
        }
        if (!url.contains("://")) {
            url = "http://" + url;
        }
        prefs.edit().putString(KEY_URL, url).apply();
        bar.setText(url);
        web.loadUrl(url);
    }

    private void askUrl() {
        final EditText input = new EditText(this);
        input.setSingleLine(true);
        input.setHint("http://192.168.1.10:2096");
        input.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        new AlertDialog.Builder(this)
                .setTitle("Адрес панели Xray-protect")
                .setMessage("Введите адрес вашей панели (IP сервера и порт)")
                .setView(input)
                .setCancelable(false)
                .setPositiveButton("Подключиться", (d, w) ->
                        load(input.getText().toString().trim()))
                .show();
    }

    @Override
    public boolean onKeyDown(int keyCode, KeyEvent event) {
        if (keyCode == KeyEvent.KEYCODE_MENU) {
            askUrl();
            return true;
        }
        if (keyCode == KeyEvent.KEYCODE_BACK && web.canGoBack()) {
            web.goBack();
            return true;
        }
        return super.onKeyDown(keyCode, event);
    }
}
