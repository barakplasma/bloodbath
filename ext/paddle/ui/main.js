// Settings → Extensions → Paddle (PocketOne ext/paddle): under the section's form, which settings/v1 renders, the steps that
// connect Paddle. Billing's script (ext/billing/ui) draws them. Served at /_/extensions/paddle/main.js.
document.addEventListener("mount:settingsSection:paddle", (e) => {
    const billing = window.pocketone?.billing;
    if (!billing) {
        e.detail.append(t.p({ className: "txt-hint m-t-base" },
            "The webhook's address comes from the Billing extension, which isn't in this app's build. Paddle needs it to sell."));
        return;
    }
    const p = (...text) => t.p(null, ...text);
    billing.processorSteps(e.detail, "paddle", (values) => [
        {
            title: "Paste the API key and the client-side token",
            done: values.apiKeySet && !!values.clientToken,
            body: [
                p("In Paddle, open Developer tools → Authentication. Make an API key and a client-side token, and paste both above. Press Test, then Save."),
                p("Both have to be from the same account. The sandbox is a separate account with its own keys, where no money moves."),
            ],
        },
        {
            title: "Add the webhook",
            done: values.webhookSecretSet,
            body: [
                p("In Paddle, open Developer tools → Notifications and add a destination at the webhook URL above, with the events below."),
                p("Then paste the secret key of the destination (pdl_ntfset_) above and save."),
                billing.eventList(values.events),
            ],
        },
        {
            title: "Add something to sell",
            body: [p("A SKU says what it gives the buyer. Its price is made at Paddle, and you copy the price's id to the SKU."),
                t.a({ href: "#/billing/skus", className: "btn sm secondary" }, t.span({ className: "txt" }, "Open SKUs"))],
        },
    ]);
});
