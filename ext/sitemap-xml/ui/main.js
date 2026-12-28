// The sitemap.xml section on Settings → Extensions (PocketOne ext/sitemap-xml) is a settings/v1 form; this adds the file under it, as
// a visitor gets it. Served at /_/extensions/sitemap-xml/main.js.
(() => {
    const PATH = "/sitemap.xml";
    const MOST = 20000; // characters shown

    function served() {
        const data = store({ loading: true, status: 0, text: "", cut: false });

        async function load() {
            try {
                // without the sign-in, and not from the browser's cache
                const res = await fetch(app.pb.buildURL(PATH), { cache: "no-store", credentials: "omit" });
                const text = res.ok ? await res.text() : "";
                data.cut = text.length > MOST;
                data.text = data.cut ? text.slice(0, text.lastIndexOf("\n", MOST) + 1 || MOST) : text;
                data.status = res.status;
            } catch (_) {
                data.status = 0;
            }
            data.loading = false;
        }
        load();

        const open = (text) => t.a({ href: app.pb.buildURL(PATH), target: "_blank", rel: "noopener noreferrer" }, text);
        const el = t.div({ className: "m-b-base" }, () => {
            if (data.loading) return null;
            if (data.status === 200) {
                return t.details({ className: "accordion" },
                    t.summary({}, t.i({ className: "ri-file-text-line", ariaHidden: true }), t.span({ className: "txt" }, "The file as it's served")),
                    t.div({ className: "accordion-content" },
                        app.components.codeBlock({ language: "html", value: data.text }),
                        data.cut ? t.p({ className: "txt-hint txt-sm" }, "This is the start of it. ", open("Open " + PATH), " for the rest.") : null));
            }
            if (data.status === 404) {
                return t.p({ className: "txt-hint" }, "There's no /sitemap.xml now: it has no page to list. That's also so while the app is in dev mode or robots.txt keeps it out of search.");
            }
            return t.div({ className: "alert warning" }, data.status ? `${PATH} answers ${data.status} now.` : `${PATH} couldn't be loaded.`);
        });
        return { el, load };
    }

    document.addEventListener("mount:settingsSection:sitemap-xml", (e) => {
        const file = served();
        e.detail.append(file.el);
        e.detail.addEventListener("saved", file.load);
    });
})();
