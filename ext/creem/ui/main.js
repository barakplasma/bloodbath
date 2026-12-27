// Settings → Extensions → Creem (PocketOne ext/creem): under the section's form, which settings/v1 renders, the steps that
// connect Creem. Billing's script (ext/billing/ui) draws them. Served at /_/extensions/creem/main.js.
document.addEventListener("mount:settingsSection:creem", (e) => {
    const billing = window.pocketone?.billing;
    if (!billing) {
        e.detail.append(t.p({ className: "txt-hint m-t-base" },
            "The webhook's address comes from the Billing extension, which isn't in this app's build. Creem needs it to sell."));
        return;
    }
    const p = (...text) => t.p(null, ...text);
    billing.processorSteps(e.detail, "creem", (values) => [
        {
            title: "Paste the API key",
            done: values.apiKeySet,
            body: [
                p("In Creem, open Developers and copy the API key. Paste it above, press Test, then Save."),
                p("With Test Mode on, Creem shows a test key (creem_test_), which uses its test API, where no money moves."),
            ],
        },
        {
            title: "Add the webhook",
            done: values.webhookSecretSet,
            body: [
                p("In Creem, open Developers → Webhooks and add a webhook at the webhook URL above, with the events below. Test mode has its own webhooks."),
                p("Then paste the secret of the webhook above and save."),
                billing.eventList(values.events),
            ],
        },
        {
            title: "Add something to sell",
            body: [p("A SKU says what it gives the buyer. Its price is made at Creem, and you copy the price's id to the SKU."),
                t.a({ href: "#/billing/skus", className: "btn sm secondary" }, t.span({ className: "txt" }, "Open SKUs"))],
        },
    ]);
});
