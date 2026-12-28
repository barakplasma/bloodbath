// Settings → Extensions → Litestream (PocketOne ext/litestream): how far back the database can be restored, and
// restoring it (litestream/v1). It goes above the section's form (where the history is kept), which settings/v1 renders.
// Served at /_/extensions/litestream/main.js.
(() => {
    const API = "/api/_c/litestream/v1";
    const PLACES = { s3: "in your S3 bucket", storage: "in the server's storage", local: "on the server's disk" };

    const status = () => app.pb.send(API, { requestKey: null });
    const two = (n) => String(n).padStart(2, "0");
    const day = (d) => `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
    const time = (d) => `${two(d.getHours())}:${two(d.getMinutes())}:${two(d.getSeconds())}`;
    const moment = (d) => `${day(d)} ${time(d)}`; // in the browser's time, to the second
    const inputValue = (d) => `${day(d)}T${time(d)}`; // the same, as a datetime-local input has it
    const utc = (d) => d.toISOString().slice(0, 19).replace("T", " ") + " UTC";

    // The app restarts to apply a restore: this asks until it answers again and the restore is done. An answer that the
    // sign-in is no good counts too, since the superusers are the restored ones by then.
    async function waitUntilBack() {
        for (let i = 0; i < 180; i++) {
            await new Promise((r) => setTimeout(r, 1000));
            try {
                if (!(await status()).restoring) return true;
            } catch (err) {
                if (err?.status === 401 || err?.status === 403) return true;
            }
        }
        return false;
    }

    // openRestore asks for the moment to be typed, then restores to it. started is called once the app has taken it.
    function openRestore(at, started) {
        const id = "litestream_restore_" + app.utils.randomString();
        const data = store({ typed: "", saving: false });
        const matches = () => data.typed.trim() === moment(at);

        async function submit() {
            if (data.saving || !matches()) return;
            data.saving = true;
            try {
                await app.pb.send(API + "/restore", { method: "POST", body: { at: at.toISOString() }, requestKey: null });
            } catch (err) {
                data.saving = false;
                app.checkApiError(err);
                return;
            }
            data.saving = false;
            app.modals.close(modal);
            started();
        }

        const modal = t.div(
            { pbEvent: "litestreamRestoreModal", className: "modal popup", onbeforeclose: () => !data.saving, onafterclose: (el) => el?.remove() },
            t.header({ className: "modal-header" }, t.h6({}, "Restore the database")),
            t.form({ id, className: "modal-content", autocomplete: "off", onsubmit: (e) => { e.preventDefault(); submit(); } },
                t.div({ className: "alert danger m-b-base" }, t.div({ className: "content" },
                    t.p({}, "The database goes back to ", t.strong({}, moment(at)), ` (${utc(at)}), and the app restarts.`),
                    t.p({}, "Changes made after that are replaced: records, collections, settings and accounts, superusers included. Uploaded files stay as they are."))),
                t.div({ className: "m-b-sm" }, "Type ", t.span({ className: "label" }, moment(at), app.components.copyButton(moment(at))), " to confirm:"),
                t.div({ className: "field required" },
                    t.label({ htmlFor: id + "_typed" }, "Date and time"),
                    t.input({ id: id + "_typed", type: "text", required: true, value: () => data.typed, oninput: (e) => (data.typed = e.target.value) }))),
            t.footer({ className: "modal-footer" },
                t.button({ type: "button", className: "btn transparent m-r-auto", disabled: () => data.saving, onclick: () => app.modals.close(modal) },
                    t.span({ className: "txt" }, "Cancel")),
                t.button({ "html-form": id, type: "submit", className: () => `btn expanded danger ${data.saving ? "loading" : ""}`, disabled: () => data.saving || !matches() },
                    t.span({ className: "txt" }, "Restore"))));
        document.body.appendChild(modal);
        app.modals.open(modal);
    }

    function part() {
        const data = store({ loading: true, failed: "", restoring: false, lost: false, st: null, at: "" });

        async function wait() {
            data.restoring = true;
            if (await waitUntilBack()) window.location.reload();
            else data.lost = true;
        }

        async function load() {
            try {
                const st = await status();
                data.st = st;
                data.failed = "";
                if (st.window) data.at = inputValue(new Date(Math.max(earliest(st), Date.now() - 5 * 60 * 1000)));
                if (st.restoring && !data.restoring) wait();
            } catch (err) {
                // such as a bucket that can't be opened: the form below is where to fix it
                data.failed = err?.response?.message || err?.message || "no answer";
            }
            data.loading = false;
        }

        const earliest = (st) => Date.parse(st.window.earliest) + 1000; // the input has whole seconds

        // The last restore, with a button that puts the last whole second before it in the input, while the history has it.
        function lastRestore(st) {
            const { last } = st;
            if (!last) return null;
            if (last.error) return t.div({ className: "alert danger m-b-sm" }, `The last restore, on ${moment(new Date(last.done))}, failed: ${last.error}`);
            const before = new Date(Math.ceil(Date.parse(last.done) / 1000) * 1000 - 1000);
            return t.div({ className: "alert info m-b-sm" },
                `Last restore: to ${moment(new Date(last.at))}, on ${moment(new Date(last.done))}. `,
                before >= earliest(st)
                    ? t.button({ type: "button", className: "btn sm secondary", onclick: () => (data.at = inputValue(before)) }, t.span({ className: "txt" }, "Use the time just before it"))
                    : null);
        }

        function submit(e) {
            e.preventDefault();
            const at = new Date(data.at);
            if (isNaN(at)) {
                app.toasts.error("Pick the date and time to restore to.");
                return;
            }
            openRestore(at, wait);
        }

        load();
        const el = t.div({ className: "m-b-base" },
            t.h6({ className: "m-b-xs" }, "Restore the database"),
            () => {
                if (data.loading) return t.div({ className: "block txt-center" }, t.span({ className: "loader" }));
                if (data.lost) return t.div({ className: "alert warning" }, "The app hasn't come back yet. Look at its log, then reload this page.");
                if (data.restoring) return t.div({ className: "alert info", role: "status" }, "Restoring. The app restarts; this page reloads when it's back.");
                if (data.failed) return t.div({ className: "alert danger", role: "alert" }, "The history can't be read: ", data.failed);
                const st = data.st;
                if (!st.window) return t.p({ className: "txt-hint" }, "No history yet. It starts with the first change to the database.");
                const from = new Date(st.window.earliest), to = new Date(st.window.latest);
                return t.div({},
                    t.p({ className: "txt-hint" },
                        `To any second from ${moment(from)} to ${moment(to)}, in your time. It covers records, collections and settings, not uploaded files. `,
                        `The history is kept ${PLACES[st.destination]}${st.size ? ` and takes ${app.utils.formattedFileSize(st.size)}` : ""}.`),
                    lastRestore(st),
                    t.form({ className: "flex gap-10", onsubmit: submit },
                        t.div({ className: "field" },
                            t.label({ htmlFor: "litestream-restore-at" }, "Restore to"),
                            t.input({ id: "litestream-restore-at", type: "datetime-local", step: 1, required: true, min: inputValue(new Date(earliest(st))), max: inputValue(new Date()),
                                value: () => data.at, onchange: (e) => (data.at = e.target.value) })),
                        t.button({ type: "submit", className: "btn warning" }, t.span({ className: "txt" }, "Restore…"))));
            });
        return { el, load };
    }

    document.addEventListener("mount:settingsSection:litestream", (e) => {
        const top = part();
        e.detail.prepend(top.el);
        e.detail.addEventListener("saved", top.load); // the history may have moved
    });
})();
