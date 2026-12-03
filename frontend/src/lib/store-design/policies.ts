import type { StoreDesign } from "./types";

export type PolicyKind = "privacy" | "terms";

export function storePolicy(design: StoreDesign, kind: PolicyKind) {
  if (kind === "privacy") {
    return {
      title: design.privacyTitle?.trim() || "Privacy Policy",
      body: design.privacyBody ?? [
        `When you place an order, ${design.storeName} uses the contact details, delivery address and items you submit to process your purchase, arrange delivery and respond to order questions.`,
        "Order details are shared with the services involved in fulfilling your order, such as the payment provider or courier. You can review optional measurement and advertising settings under Privacy choices.",
      ].join("\n\n"),
    };
  }
  return {
    title: design.termsTitle?.trim() || "Terms & Conditions",
    body: design.termsBody ?? [
      `You are shopping with ${design.storeName}. Review the selected items, quantities, prices, delivery charge and payment method at checkout before submitting your order.`,
      "Use accurate contact and delivery details so the store can fulfil your order. For a change, cancellation or problem with a delivery, contact the store with your order number.",
      design.returnPolicy && `Returns\n${design.returnPolicy}`,
    ].filter(Boolean).join("\n\n"),
  };
}
