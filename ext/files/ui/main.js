// The Files page of PocketBase's dashboard: the app's folder on the server, read-only. It calls files/v1, as Superdash's
// page (../superdash) does. Served at /_/extensions/files/main.js.
(() => {
    const API = "/api/_c/files/v1";
    const PART = 256 * 1024; // how much of a file is shown at a time

    const icon = (name) => t.i({ className: name, ariaHidden: true });
    const txt = (...children) => t.span({ className: "txt" }, ...children);
    const hint = (...children) => t.span({ className: "txt-hint" }, ...children);
    const size = (bytes) => app.utils.formattedFileSize(bytes || 0);
    const date = (value) => app.components.formattedDate({ value });
    const href = (path) => "#/files" + (path ? "?path=" + encodeURIComponent(path) : "");
    const get = (op, query) => app.pb.send(API + op, { query, requestKey: null });

    async function download(paths) {
        try {
            const link = await app.pb.send(API + "/share", { method: "POST", body: { paths }, requestKey: null });
            app.utils.download(app.pb.buildURL(link.url), link.name);
        } catch (err) {
            app.checkApiError(err);
        }
    }

    // a file as plain text: a log's end, or the start of anything else and more on request
    function openFile(path) {
        const log = path.startsWith("logs/");
        const data = store({ loading: false, error: "", file: null, text: "" });

        async function load(more) {
            data.loading = true;
            data.error = "";
            try {
                const file = await get("/text", { path, limit: PART, offset: more ? data.file.next : log ? -PART : 0 });
                data.text = more ? data.text + file.text : file.text;
                data.file = file;
            } catch (err) {
                data.error = err?.status === 415 ? "This isn't a text file. You can download it." : err?.response?.message || "The file couldn't be read.";
            }
            data.loading = false;
            if (log && !more) requestAnimationFrame(() => (body.scrollTop = body.scrollHeight)); // the newest lines
        }

        const body = t.div({ className: "modal-content" },
            () => (data.file ? t.p({ className: "txt-hint txt-sm m-b-sm" }, size(data.file.size),
                log && data.file.offset > 0 ? ". Only the end is shown. Download it for all of it." : "") : null),
            () => (data.error ? t.div({ className: "alert warning" }, data.error) : null),
            () => (data.file && !data.error
                ? data.text ? t.pre({ className: "txt-code", tabIndex: 0, style: "white-space:pre-wrap;overflow-wrap:anywhere;user-select:text", textContent: () => data.text }) : hint("The file is empty.")
                : null),
            () => (data.loading ? t.div({ className: "block txt-center p-base" }, t.span({ className: "loader" })) : null));
        const modal = t.div({ className: "modal", onafterclose: (el) => el.remove() },
            t.header({ className: "modal-header isolated" }, t.h6({ className: "modal-title txt-ellipsis", title: path }, path)),
            body,
            t.footer({ className: "modal-footer" },
                t.button({ type: "button", className: "btn transparent m-r-auto", onclick: () => app.modals.close(modal) }, txt("Close")),
                log ? t.button({ type: "button", className: "btn secondary", disabled: () => data.loading, onclick: () => load() }, icon("ri-refresh-line"), txt("Reload")) : null,
                t.button({ type: "button", className: "btn secondary", hidden: () => !data.file?.next || !!data.error, disabled: () => data.loading, onclick: () => load(true) }, txt("Show more")),
                t.button({ type: "button", className: "btn", onclick: () => download([path]) }, icon("ri-download-line"), txt("Download"))));
        document.body.appendChild(modal);
        app.modals.open(modal);
        load();
    }

    const icons = { folder: "ri-folder-line", file: "ri-file-line", link: "ri-links-line", other: "ri-file-line" };

    app.store.headerLinks.splice(Math.max(app.store.headerLinks.length - 1, 0), 0, { href: "#/files", icon: "ri-folder-line", label: "Files" });

    app.routes.superuserOnly("#/files", (route) => {
        const here = route.query?.path?.[0] || "";
        const names = here.split("/").filter(Boolean);
        const join = (name) => (here ? here + "/" : "") + name;
        const data = store({ loading: true, entries: [], open: false, total: 0, next: "", error: "", picked: {} });
        const picked = () => Object.keys(data.picked).filter((p) => data.picked[p]);
        const open = () => data.entries.filter((e) => e.open);

        async function load(more) {
            data.loading = true;
            try {
                const list = await get("", { path: here, after: more ? data.next : "", limit: 200 });
                data.entries = more ? [...data.entries, ...list.entries] : list.entries;
                data.open = list.open;
                data.total = list.total;
                data.next = list.next || "";
                data.error = "";
                if (!more) data.picked = {};
            } catch (err) {
                data.error = err?.response?.message || "The folder couldn't be read.";
                if (!err?.status || err.status === 401) app.checkApiError(err);
            }
            data.loading = false;
        }

        function row(e) {
            const path = join(e.name);
            const label = [icon(icons[e.kind] + " m-r-5"), txt(e.name)];
            return t.tr({},
                t.td({ className: "min-width" }, e.open ? t.div({ className: "field" }, t.input({
                    type: "checkbox", id: "files_" + path, checked: () => !!data.picked[path], onchange: (ev) => (data.picked = { ...data.picked, [path]: ev.target.checked }),
                }), t.label({ htmlFor: "files_" + path, ariaLabel: "Select " + e.name })) : null),
                t.td({}, e.list ? t.a({ href: href(path) }, label)
                    : e.open ? t.a({ href: href(here), onclick: (ev) => { ev.preventDefault(); openFile(path); } }, label)
                    : t.span({ className: "txt-hint" }, label)),
                t.td({ className: "txt-right txt-nowrap" }, e.kind === "file" ? size(e.size) : e.kind === "link" ? hint("Link") : ""),
                t.td({ className: "txt-nowrap" }, date(e.modified)),
                t.td({ className: "col-type-action min-width" }, e.open ? t.button({
                    type: "button", className: "btn sm circle transparent secondary", ariaLabel: app.attrs.tooltip("Download"), onclick: () => download([path]),
                }, icon("ri-download-line")) : null));
        }

        app.store.title = names.at(-1) || "Files";
        load();

        return t.div({ className: "page page-files" }, t.div({ className: "page-content full-height" },
            t.header({ className: "page-header flex-nowrap" },
                t.nav({ className: "breadcrumbs" },
                    t.div({}, names.length ? t.a({ href: href("") }, "Files") : "Files"),
                    ...names.map((name, i) => t.div({}, i < names.length - 1 ? t.a({ href: href(names.slice(0, i + 1).join("/")) }, name) : name))),
                t.div({ className: "page-header-secondary-btns" }, app.components.refreshButton({ onclick: () => load() })),
                t.div({ className: "page-header-primary-btns" },
                    t.button({ type: "button", className: "btn", hidden: () => !picked().length && !data.open, onclick: () => download(picked().length ? picked() : [here]) },
                        icon("ri-download-line"), txt(() => (picked().length ? `Download selected (${picked().length})` : "Download folder"))))),
            () => (data.error ? t.div({ className: "alert danger m-b-sm" }, data.error) : null),
            here ? () => (!data.loading && !data.open && !data.error ? t.p({ className: "txt-hint m-b-sm" }, "Files in here can't be opened or downloaded. To get the data, make a backup.") : null)
                : t.p({ className: "txt-hint m-b-sm" }, "The app's folder on the server. Open or download its code and logs. The data folder shows names and sizes only."),
            t.div({ className: "page-table-wrapper", style: "overflow-x:auto" }, t.table({ className: "responsive-table" },
                t.thead({ className: "sticky" }, t.tr({},
                    t.th({ className: "min-width" }, () => (open().length ? t.div({ className: "field" }, t.input({
                        type: "checkbox", id: "files_all", checked: () => picked().length === open().length,
                        onchange: (ev) => (data.picked = ev.target.checked ? Object.fromEntries(open().map((e) => [join(e.name), true])) : {}),
                    }), t.label({ htmlFor: "files_all", ariaLabel: "Select all" })) : null)),
                    t.th({}, "Name"), t.th({ className: "txt-right" }, "Size"), t.th({}, "Modified"), t.th({ className: "col-type-action min-width" }))),
                t.tbody({}, () => {
                    if (data.entries.length) return data.entries.map(row);
                    return t.tr({}, t.td({ colSpan: 99, className: "txt-center txt-hint" }, data.loading ? t.span({ className: "skeleton-loader" }) : data.error ? "" : "This folder is empty."));
                }))),
            () => (data.next ? t.div({ className: "block txt-center m-t-sm" }, t.button({
                type: "button", className: "btn secondary", disabled: () => data.loading, onclick: () => load(true),
            }, txt("Show more"))) : null),
            t.footer({ className: "page-footer" }, t.span({ className: "total-count" }, "Total: ", () => data.total), app.components.credits())));
    });
})();
