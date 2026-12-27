// Settings → Extensions → Stripe (PocketOne ext/stripe): under the section's form, which settings/v1 renders, the steps that
// connect Stripe. Billing's script (ext/billing/ui) draws them. Served at /_/extensions/stripe/main.js.
document.addEventListener("mount:settingsSection:stripe", (e) => {
    const billing = window.pocketone?.billing;
    if (!billing) {
        e.detail.append(t.p({ className: "txt-hint m-t-base" },
            "The webhook's address comes from the Billing extension, which isn't in this app's build. Stripe needs it to sell."));
        return;
    }
    const p = (...text) => t.p(null, ...text);
    billing.processorSteps(e.detail, "stripe", (values) => [
        {
            title: "Paste the secret key",
            done: values.secretKeySet,
            body: [
                p("In Stripe, open Developers → API keys and copy the secret key. Paste it above, press Test, then Save."),
                p("A test key (sk_test_) uses the sandbox, where no money moves."),
                p("A restricted key (rk_) works when it can write Checkout Sessions, subscriptions and refunds, and read prices, customers, invoices and payments."),
            ],
        },
        {
            title: "Add the webhook",
            done: values.webhookSecretSet,
            body: [
                p("In Stripe, open Developers → Webhooks and add an endpoint at the webhook URL above, with the events below."),
                p("Then paste the signing secret of the endpoint (whsec_) above and save."),
                billing.eventList(values.events),
            ],
        },
        {
            title: "Add something to sell",
            body: [p("A SKU says what it gives the buyer. Its price is made at Stripe, and you copy the price's id to the SKU."),
                t.a({ href: "#/billing/skus", className: "btn sm secondary" }, t.span({ className: "txt" }, "Open SKUs"))],
        },
    ]);
});
