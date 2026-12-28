// Settings → Extensions → Amazon SES (PocketOne ext/ses): under the section's form, which settings/v1 renders, a
// checklist that says, step by step, whether this app gets bounces and complaints from SES, ending with a test bounce
// through SES's mailbox simulator. Steps the app can see tick themselves; the ones in the AWS console are ticked by hand.
// Served at /_/extensions/ses/main.js.
{
    const API = "/api/_ext/ses/";
    const icons = {
        done: "ri-checkbox-circle-fill txt-success",
        todo: "ri-checkbox-blank-circle-line txt-hint",
        waiting: "ri-loader-4-line txt-warning",
        failed: "ri-close-circle-fill txt-danger",
    };
    const words = { done: "done", waiting: "waiting", failed: "failed" };

    document.addEventListener("mount:settingsSection:ses", (e) => {
        const data = store({ setup: null, busy: false });
        let timer;
        let gone = false;

        // show redraws only what changed, so a step you opened stays open while a test waits
        function show(setup) {
            clearTimeout(timer);
            if (gone) return;
            if (JSON.stringify(setup) !== JSON.stringify(data.setup)) data.setup = setup;
            if (setup.steps.some((s) => s.state === "waiting")) timer = setTimeout(load, 4000);
        }
        async function load() {
            try {
                show(await app.pb.send(API + "setup", { requestKey: null }));
            } catch (err) {
                app.checkApiError(err);
            }
        }
        async function post(op, body) {
            data.busy = true;
            try {
                show(await app.pb.send(API + op, { method: "POST", body, requestKey: null }));
            } catch (err) {
                app.checkApiError(err);
            }
            data.busy = false;
        }

        const button = (text, onclick) => t.button({ type: "button", className: () => `btn sm secondary ${data.busy ? "loading" : ""}`, disabled: () => data.busy, onclick },
            t.span({ className: "txt" }, text));

        const step = (s, i, open) => t.details({ className: "accordion", open },
            t.summary(null,
                t.i({ className: icons[s.state] || icons.todo, ariaHidden: true }),
                t.span({ className: "txt" }, `${i + 1}. ${s.title}`),
                words[s.state] ? t.span({ className: "txt-hint" }, ` (${words[s.state]})`) : null),
            t.div({ className: "content" },
                ...(s.body || []).map((p) => t.p(null, p)),
                s.id === "subscribe" ? t.p(null, t.code(null, data.setup.endpoint), " ", app.components.copyButton(data.setup.endpoint)) : null,
                s.detail ? t.p({ className: s.state === "failed" ? "txt-danger" : "txt-hint" }, s.detail) : null,
                s.manual ? button(s.state === "done" ? "Mark as not done" : "Mark as done", () => post("tick", { step: s.id, done: s.state !== "done" })) : null,
                s.action ? button(s.state === "todo" ? s.action : "Send another test bounce", () => post("test")) : null));

        e.detail.append(t.div({
            className: "m-t-base",
            onunmount: () => {
                gone = true;
                clearTimeout(timer);
            },
        }, () => {
            const setup = data.setup;
            if (!setup) return null;
            const done = setup.steps.filter((s) => s.state === "done").length;
            const next = setup.steps.findIndex((s) => s.state !== "done");
            return [
                t.hr(),
                t.h6({ className: "m-b-xs" }, "Bounce reporting"),
                t.p({ className: "txt-hint m-b-sm" }, setup.verified
                    ? `Bounces and complaints reach this app. Verified ${new Date(setup.verified).toLocaleString()}.`
                    : `Bulk mail waits until a bounce has come back from SES. ${done} of ${setup.steps.length} steps are done.`),
                ...setup.steps.map((s, i) => step(s, i, s.state === "failed" || s.state === "waiting" || (!setup.verified && i === next))),
            ];
        }));
        e.detail.addEventListener("saved", load); // the endpoint may have changed
        load();
    });
}
