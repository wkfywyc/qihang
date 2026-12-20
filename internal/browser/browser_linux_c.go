//go:build linux

package browser

/*
#include <stdlib.h>
#include <string.h>
#include <gtk/gtk.h>
#include <webkit2/webkit.h>

// Defined by //export in browser_linux.go. Declared here explicitly so the C
// half compiles cleanly under C99 (no implicit function declarations).
extern int  qihangGoDecidePolicy(char* uri, char* base);
extern void qihangGoOpenExternal(char* uri);
extern void qihangGoWindowClosed(char* id);
extern void qihangGoWindowReady(void* win, char* id);

typedef struct {
    char *title, *url, *base, *userDataDir, *id;
    char *externalLabel, *minLabel, *closeLabel, *guard, *theme;
    int isFloat;
    int backdrop;
    int x, y;
} BrowserArgs;

static void free_args(BrowserArgs *a) {
    if (!a) return;
    free(a->title); free(a->url); free(a->base); free(a->userDataDir); free(a->id);
    free(a->externalLabel); free(a->minLabel); free(a->closeLabel); free(a->guard);
    free(a->theme);
    free(a);
}

// GTK 3.16 deprecated gtk_widget_override_* but still ships them through
// 3.24; using them here avoids CssProvider lifetime bookkeeping for a bar
// that is rebuilt on every appearance switch anyway.
static void set_child_fg(GtkWidget *w, gpointer data) {
    gtk_widget_override_color(w, GTK_STATE_FLAG_NORMAL, (const GdkRGBA *)data);
}

static void apply_theme(GtkWidget *win, const char *theme) {
    GtkWidget *bar = GTK_WIDGET(g_object_get_data(G_OBJECT(win), "qihang-bar"));
    if (!bar) return;
    GdkRGBA bg, fg;
    if (theme && strcmp(theme, "light") == 0) {
        gdk_rgba_parse(&bg, "#f3f5f9");
        gdk_rgba_parse(&fg, "#1c2028");
    } else {
        gdk_rgba_parse(&bg, "#191c23");
        gdk_rgba_parse(&fg, "#e6e9ef");
    }
    gtk_widget_override_background_color(bar, GTK_STATE_FLAG_NORMAL, &bg);
    gtk_container_foreach(GTK_CONTAINER(bar), set_child_fg, &fg);
}

// B3: true only when the display really provides a 32-bit rgba visual and a
// compositor. Without it GTK falls back to an opaque visual and
// app-paintable would produce a black window.
static int qihang_rgba_supported(void) {
    GdkScreen *screen = gdk_screen_get_default();
    return screen && gdk_screen_get_rgba_visual(screen) != NULL;
}

static void qihang_set_webview_bg(GtkWidget *win, int transparent) {
    GtkWidget *wv = GTK_WIDGET(g_object_get_data(G_OBJECT(win), "qihang-wv"));
    if (!wv) return;
    GdkRGBA c;
    if (transparent) gdk_rgba_parse(&c, "rgba(0,0,0,0)");
    else gdk_rgba_parse(&c, "#ffffff");
    webkit_web_view_set_background_color(WEBKIT_WEB_VIEW(wv), &c);
}

// Runtime switch: gtk_widget_set_visual must happen BEFORE realise, so the
// rgba visual is chosen in create_window_impl from the initial backdrop.
// Here we can only toggle app-paintable and the WebView background. The
// platform-window WebView stays OPAQUE on purpose (console text / API keys /
// billing must never sit on a transparent surface); only the self-drawn
// 32px bar and the mini window's own plate see the desktop.
static void qihang_apply_backdrop(GtkWidget *win, int kind) {
    if (!win || !g_object_get_data(G_OBJECT(win), "qihang-rgba")) return;
    int on = (kind == 2 || kind == 3 || kind == 4);
    gtk_widget_set_app_paintable(win, on ? TRUE : FALSE);
    if (g_object_get_data(G_OBJECT(win), "qihang-isfloat")) {
        qihang_set_webview_bg(win, on);
    }
    gtk_widget_queue_draw(win);
}

static void on_min_clicked(GtkButton *b, gpointer data) {
    (void)b;
    gtk_window_iconify(GTK_WINDOW(data));
}

static void on_close_clicked(GtkButton *b, gpointer data) {
    (void)b;
    gtk_widget_destroy(GTK_WIDGET(data));
}

static void on_external_clicked(GtkButton *b, gpointer data) {
    (void)b;
    GtkWidget *win = GTK_WIDGET(data);
    WebKitWebView *wv = WEBKIT_WEB_VIEW(g_object_get_data(G_OBJECT(win), "qihang-wv"));
    const char *uri = wv ? webkit_web_view_get_uri(wv) : NULL;
    if (!uri) uri = (const char *)g_object_get_data(G_OBJECT(win), "qihang-base");
    if (uri) qihangGoOpenExternal((char *)uri);
}

static void on_destroy(GtkWidget *w, gpointer data) {
    (void)data;
    char *id = (char *)g_object_get_data(G_OBJECT(w), "qihang-id");
    if (id) qihangGoWindowClosed(id);
}

// WebKitGTK's equivalent of WebView2 NewWindowRequested: decide-policy with
// type NEW_WINDOW_ACTION decides every popup before it can appear.
static gboolean on_decide_policy(WebKitWebView *wv, WebKitPolicyDecision *decision,
                                 WebKitPolicyDecisionType type, gpointer data) {
    if (type != WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION) return FALSE;
    WebKitNavigationPolicyDecision *nd = WEBKIT_NAVIGATION_POLICY_DECISION(decision);
    WebKitURIRequest *req = webkit_navigation_policy_decision_get_request(nd);
    const char *uri = webkit_uri_request_get_uri(req);
    const char *base = (const char *)g_object_get_data(G_OBJECT(data), "qihang-base");
    int action = qihangGoDecidePolicy((char *)uri, (char *)(base ? base : ""));
    webkit_policy_decision_ignore(decision);          // never spawn a bare popup
    if (action == 1) {
        // Route through Go so launch.OpenExternal can reject non-http(s)
        // schemes before xdg-open/ShellExecute ever sees them.
        qihangGoOpenExternal((char *)uri);
    } else if (action == 2) {
        webkit_web_view_load_uri(wv, uri);            // same-site: current window
    }
    return TRUE;
}

static GtkWidget *on_create(WebKitWebView *wv, WebKitNavigationAction *action, gpointer data) {
    (void)wv; (void)action; (void)data;
    return NULL; // handled by on_decide_policy
}

static void *create_window_impl(BrowserArgs *a) {
    // GTK is already initialised by the Wails workbench window; all widget
    // calls run on that GTK main loop via g_idle_add.

    GtkWidget *win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    int wantBackdrop = (a->backdrop == 2 || a->backdrop == 3 || a->backdrop == 4);
    if (wantBackdrop && qihang_rgba_supported()) {
        GdkVisual *vis = gdk_screen_get_rgba_visual(gdk_screen_get_default());
        // Must be called before the widget is realised (show_all below).
        gtk_widget_set_visual(win, vis);
        g_object_set_data(G_OBJECT(win), "qihang-rgba", GINT_TO_POINTER(1));
    }
    if (a->isFloat) g_object_set_data(G_OBJECT(win), "qihang-isfloat", GINT_TO_POINTER(1));
    gtk_window_set_decorated(GTK_WINDOW(win), FALSE);
    gtk_window_set_default_size(GTK_WINDOW(win), a->isFloat ? 260 : 1180,
                                a->isFloat ? 260 : 820);
    gtk_window_set_title(GTK_WINDOW(win), a->title);
    if (a->isFloat) {
        // Mini window: fixed-size 260x260 at the remembered position. It has
        // no header bar and no gtk_window_set_titlebar(), so GTK gets no native
        // titlebar; dragging is handled by the page and Go moves the window.
        gtk_window_set_resizable(GTK_WINDOW(win), FALSE);
        gtk_window_set_keep_above(GTK_WINDOW(win), TRUE);
        gtk_window_set_position(GTK_WINDOW(win), GTK_WIN_POS_NONE);
        gtk_window_move(GTK_WINDOW(win), a->x, a->y);
    } else {
        gtk_window_set_position(GTK_WINDOW(win), GTK_WIN_POS_CENTER);
    }

    GtkWidget *box = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
    // The header bar exists only for platform windows. The mini window gets
    // its launch buttons and close button from the page, so it has none of
    // these widgets and apply_theme / lang_idle see NULL for them.
    GtkWidget *bar = NULL, *label = NULL, *extBtn = NULL, *minBtn = NULL, *closeBtn = NULL;
    if (!a->isFloat) {
        bar = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 0);
        gtk_widget_set_size_request(bar, -1, 32);
        gtk_widget_set_name(bar, "qihang-titlebar");

        label = gtk_label_new(a->title);
        gtk_label_set_xalign(GTK_LABEL(label), 0.0);
        gtk_widget_set_margin_start(label, 12);
        gtk_box_pack_start(GTK_BOX(bar), label, TRUE, TRUE, 0);

        extBtn = gtk_button_new_with_label(a->externalLabel);
        minBtn = gtk_button_new_with_label(a->minLabel);
        closeBtn = gtk_button_new_with_label(a->closeLabel);
        gtk_widget_set_size_request(minBtn, 90, -1);
        gtk_widget_set_size_request(closeBtn, 80, -1);
        gtk_box_pack_start(GTK_BOX(bar), extBtn, FALSE, FALSE, 0);
        gtk_box_pack_start(GTK_BOX(bar), minBtn, FALSE, FALSE, 0);
        gtk_box_pack_start(GTK_BOX(bar), closeBtn, FALSE, FALSE, 0);
    }

    // Dedicated, persistent cookie jar shared by all platform windows.
    WebKitWebsiteDataManager *mgr = webkit_website_data_manager_new(
        "base-data-directory", a->userDataDir,
        "base-cache-directory", a->userDataDir, NULL);
    WebKitWebContext *ctx = webkit_web_context_new_with_website_data_manager(mgr);
    g_object_unref(mgr);

    WebKitUserContentManager *ucm = webkit_user_content_manager_new();
    WebKitUserScript *script = webkit_user_script_new(
        a->guard, WEBKIT_USER_CONTENT_INJECT_ALL_FRAMES,
        WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
    webkit_user_content_manager_add_script(ucm, script);
    webkit_user_script_unref(script);

    GtkWidget *wv = GTK_WIDGET(g_object_new(WEBKIT_TYPE_WEB_VIEW,
        "web-context", ctx,
        "user-content-manager", ucm, NULL));
    // g_object_new takes its own references via the construction properties.
    g_object_unref(ctx);
    g_object_unref(ucm);

    GtkWidget *scrolled = gtk_scrolled_window_new(NULL, NULL);
    gtk_container_add(GTK_CONTAINER(scrolled), wv);
    if (!a->isFloat) {
        gtk_box_pack_start(GTK_BOX(box), bar, FALSE, FALSE, 0);
    }
    // The WebView (inside scrolled) takes the whole remaining space; for the
    // mini window that is the entire window.
    gtk_box_pack_start(GTK_BOX(box), scrolled, TRUE, TRUE, 0);
    gtk_container_add(GTK_CONTAINER(win), box);

    g_object_set_data_full(G_OBJECT(win), "qihang-id", strdup(a->id), free);
    g_object_set_data_full(G_OBJECT(win), "qihang-base", strdup(a->base), free);
    g_object_set_data(G_OBJECT(win), "qihang-wv", wv);
    g_object_set_data(G_OBJECT(win), "qihang-bar", bar);
    g_object_set_data(G_OBJECT(win), "qihang-label", label);
    g_object_set_data(G_OBJECT(win), "qihang-ext", extBtn);
    g_object_set_data(G_OBJECT(win), "qihang-min", minBtn);
    g_object_set_data(G_OBJECT(win), "qihang-close-btn", closeBtn);

    if (!a->isFloat) {
        g_signal_connect(extBtn, "clicked", G_CALLBACK(on_external_clicked), win);
        g_signal_connect(minBtn, "clicked", G_CALLBACK(on_min_clicked), win);
        g_signal_connect(closeBtn, "clicked", G_CALLBACK(on_close_clicked), win);
    }
    g_signal_connect(win, "destroy", G_CALLBACK(on_destroy), NULL);
    g_signal_connect(wv, "decide-policy", G_CALLBACK(on_decide_policy), win);
    g_signal_connect(wv, "create", G_CALLBACK(on_create), win);

    webkit_web_view_load_uri(WEBKIT_WEB_VIEW(wv), a->url);
    apply_theme(win, a->theme);
    gtk_widget_show_all(win);
    qihang_apply_backdrop(win, a->backdrop);
    return (void *)win;
}

static gboolean create_idle(gpointer data) {
    BrowserArgs *a = (BrowserArgs *)data;
    void *win = create_window_impl(a);
    qihangGoWindowReady(win, a->id);
    free_args(a);
    return G_SOURCE_REMOVE;
}

void qihang_browser_new_async(char *title, char *url, char *base,
                              char *userDataDir, char *id,
                              char *externalLabel, char *minLabel,
                              char *closeLabel, char *guard, char *theme,
                              int isFloat, int backdrop, int x, int y) {
    BrowserArgs *a = (BrowserArgs *)calloc(1, sizeof(BrowserArgs));
    a->title = strdup(title); a->url = strdup(url); a->base = strdup(base);
    a->userDataDir = strdup(userDataDir); a->id = strdup(id);
    a->externalLabel = strdup(externalLabel); a->minLabel = strdup(minLabel);
    a->closeLabel = strdup(closeLabel); a->guard = strdup(guard);
    a->theme = strdup(theme ? theme : "dark");
    a->isFloat = isFloat;
    a->backdrop = backdrop;
    a->x = x;
    a->y = y;
    g_idle_add(create_idle, a);
}

typedef struct { void *win; int action; } WinAction;

static gboolean win_action_idle(gpointer data) {
    WinAction *wa = (WinAction *)data;
    if (wa->win) {
        if (wa->action == 0) gtk_window_present(GTK_WINDOW(wa->win));
        else gtk_widget_destroy(GTK_WIDGET(wa->win));
    }
    free(wa);
    return G_SOURCE_REMOVE;
}

void qihang_browser_focus_async(void *win) {
    WinAction *wa = (WinAction *)calloc(1, sizeof(WinAction));
    wa->win = win; wa->action = 0;
    g_idle_add(win_action_idle, wa);
}

void qihang_browser_close_async(void *win) {
    WinAction *wa = (WinAction *)calloc(1, sizeof(WinAction));
    wa->win = win; wa->action = 1;
    g_idle_add(win_action_idle, wa);
}

typedef struct { void *win; int x; int y; } MoveAction;

static gboolean move_idle(gpointer data) {
    MoveAction *a = (MoveAction *)data;
    if (a->win) gtk_window_move(GTK_WINDOW(a->win), a->x, a->y);
    free(a);
    return G_SOURCE_REMOVE;
}

void qihang_browser_move_async(void *win, int x, int y) {
    MoveAction *a = (MoveAction *)calloc(1, sizeof(MoveAction));
    a->win = win; a->x = x; a->y = y;
    g_idle_add(move_idle, a);
}

typedef struct { void *win; char *theme; } ThemeAction;

static gboolean theme_idle(gpointer data) {
    ThemeAction *a = (ThemeAction *)data;
    if (a->win) apply_theme(GTK_WIDGET(a->win), a->theme);
    free(a->theme);
    free(a);
    return G_SOURCE_REMOVE;
}

void qihang_browser_apply_theme_async(void *win, char *theme) {
    ThemeAction *a = (ThemeAction *)calloc(1, sizeof(ThemeAction));
    a->win = win;
    a->theme = strdup(theme ? theme : "dark");
    g_idle_add(theme_idle, a);
}

typedef struct { void *win; char *title, *ext, *min, *close; } LangAction;

static gboolean lang_idle(gpointer data) {
    LangAction *a = (LangAction *)data;
    if (a->win) {
        GtkWidget *win = GTK_WIDGET(a->win);
        GtkWidget *label = GTK_WIDGET(g_object_get_data(G_OBJECT(win), "qihang-label"));
        GtkWidget *ext   = GTK_WIDGET(g_object_get_data(G_OBJECT(win), "qihang-ext"));
        GtkWidget *min   = GTK_WIDGET(g_object_get_data(G_OBJECT(win), "qihang-min"));
        GtkWidget *close = GTK_WIDGET(g_object_get_data(G_OBJECT(win), "qihang-close-btn"));
        if (label) gtk_label_set_text(GTK_LABEL(label), a->title);
        if (ext)   gtk_button_set_label(GTK_BUTTON(ext), a->ext);
        if (min)   gtk_button_set_label(GTK_BUTTON(min), a->min);
        if (close) gtk_button_set_label(GTK_BUTTON(close), a->close);
        gtk_window_set_title(GTK_WINDOW(win), a->title);
    }
    free(a->title); free(a->ext); free(a->min); free(a->close);
    free(a);
    return G_SOURCE_REMOVE;
}

void qihang_browser_apply_lang_async(void *win, char *title,
                                     char *externalLabel, char *minLabel,
                                     char *closeLabel) {
    LangAction *a = (LangAction *)calloc(1, sizeof(LangAction));
    a->win = win;
    a->title = strdup(title ? title : "Qihang");
    a->ext = strdup(externalLabel ? externalLabel : "Open externally");
    a->min = strdup(minLabel ? minLabel : "Minimise");
    a->close = strdup(closeLabel ? closeLabel : "Close");
    g_idle_add(lang_idle, a);
}

typedef struct { void *win; int kind; } BackdropAction;

static gboolean backdrop_idle(gpointer data) {
    BackdropAction *a = (BackdropAction *)data;
    if (a->win) qihang_apply_backdrop(GTK_WIDGET(a->win), a->kind);
    free(a);
    return G_SOURCE_REMOVE;
}

void qihang_browser_set_backdrop_async(void *win, int kind) {
    BackdropAction *a = (BackdropAction *)calloc(1, sizeof(BackdropAction));
    a->win = win; a->kind = kind;
    g_idle_add(backdrop_idle, a);
}

int qihang_browser_rgba_supported(void) { return qihang_rgba_supported(); }

// Primary monitor work area for DefaultFloatPosition (the mini window's
// default bottom-right placement). Returns 1 on success and fills x/y/w/h in
// screen pixels. Falls back to the whole screen when the display exposes no
// primary monitor; returns 0 when there is no GDK display at all.
int qihang_browser_work_area(int *x, int *y, int *w, int *h) {
    if (!x || !y || !w || !h) return 0;
    GdkDisplay *d = gdk_display_get_default();
    if (d) {
        GdkMonitor *mon = gdk_display_get_primary_monitor(d);
        if (!mon) mon = gdk_display_get_monitor(d, 0);
        if (mon) {
            GdkRectangle r;
            gdk_monitor_get_workarea(mon, &r);
            if (r.width > 0 && r.height > 0) {
                *x = r.x; *y = r.y; *w = r.width; *h = r.height;
                return 1;
            }
        }
    }
    int sw = gdk_screen_width(), sh = gdk_screen_height();
    if (sw > 0 && sh > 0) {
        *x = 0; *y = 0; *w = sw; *h = sh;
        return 1;
    }
    return 0;
}
*/
import "C"
