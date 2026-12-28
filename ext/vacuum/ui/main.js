// The Vacuum section on Settings → Extensions (PocketOne ext/vacuum) is a settings/v1 form; this puts the databases' sizes
// and compacting them now above it (the extension's own API), and the last and next run (vacuum/v1). On a host that
// compacts its apps' databases itself there's only the host's schedule and last run. Served at /_/extensions/vacuum/main.js.
(() => {
    const API = "/api/_ext/vacuum";
    const size = (bytes) => app.utils.formattedFileSize(bytes || 0);
    const when = (v) => app.components.formattedDate({ value: v });

    // orNothing is an answer, or undefined when the app doesn't have that API: its host compacts the databases
    async function orNothing(path) {
        try {
            return await app.pb.send(path, { requestKey: null });
        } catch (err) {
            if (err?.status === 404) return undefined;
            throw err;
        }
    }

    function part() {
        const data = store({ loaded: false, own: null, status: null, starting: false });
        const running = () => data.starting || !!data.own?.running;
        let polling, gone = false;

        async function load() {
            clearTimeout(polling);
            try {
                const [own, status] = await Promise.all([orNothing(API), orNothing("/api/_c/vacuum/v1")]);
                data.own = own || null;
                data.status = status || null;
                data.loaded = true;
            } catch (err) {
                if (!gone) app.checkApiError(err);
                return;
            }
            if (data.own?.running && !gone) polling = setTimeout(load, 3000);
        }

        async function compact() {
            data.starting = true;
            try {
                const res = await app.pb.send(API + "/run", { method: "POST", requestKey: null });
                await load();
                if (res.running) app.toasts.info("Compacting takes a while. This page shows when it's done.");
                else if (data.status?.last?.error) app.toasts.error("Compacting failed.");
                else app.toasts.success("Compacted the databases.");
            } catch (err) {
                app.checkApiError(err);
                load();
            }
            data.starting = false;
        }

        function runs() {
            const { enabled, next, last } = data.status || {};
            const out = [];
            if (last?.error) {
                out.push(t.div({ className: "alert danger m-b-sm" }, "The last run, ", when(last.at), ", failed: ", last.error));
            }
            out.push(t.p({ className: "txt-hint" },
                ...(!last ? ["Not run yet."] : last.error ? [] : [
                    "Last run: ", when(last.at), ", ", size(last.saved), " given back to the disk.",
                    last.skipped?.length ? ` Skipped (not enough free space to be worth it): ${last.skipped.join(", ")}.` : "",
                ]),
                ...(enabled && next ? [" Next run: ", when(next), "."] : [])));
            return out;
        }

        load();
        const el = t.div({ className: "m-b-base", onunmount: () => { gone = true; clearTimeout(polling); } },
            () => data.own ? t.div({ className: "m-b-sm" },
                t.div({ className: "flex m-b-sm" },
                    t.h6({ className: "m-0 m-r-auto" }, "Databases"),
                    t.button({ type: "button", className: () => `btn sm secondary ${running() ? "loading" : ""}`, disabled: running, onclick: compact },
                        t.span({ className: "txt" }, "Compact now"))),
                t.table({},
                    t.thead({}, t.tr({}, t.th({}, "File"), t.th({ className: "txt-right" }, "Size"), t.th({ className: "txt-right" }, "Free space in it"))),
                    t.tbody({}, ...data.own.databases.map((d) => t.tr({},
                        t.td({ className: "txt-code" }, d.file), t.td({ className: "txt-right" }, size(d.size)), t.td({ className: "txt-right" }, d.free ? size(d.free) : "None"))))),
                t.p({ className: "txt-hint txt-sm" }, "Writes wait while the databases are compacted, and it needs free disk space about the size of the database.")) : null,
            () => (data.loaded && data.status ? runs() : null));
        return { el, load };
    }

    document.addEventListener("mount:settingsSection:vacuum", (e) => {
        const top = part();
        e.detail.prepend(top.el);
        e.detail.addEventListener("saved", top.load);
    });
})();
