import { redirect } from "next/navigation";
import { landing } from "@/lib/api/team";
import { getMemberships, requireUser } from "@/lib/server/session";

export default async function SellerDashboardEntry() {
  const [user, stores] = await Promise.all([
    requireUser("/login"),
    getMemberships(),
  ]);
  if (stores.length) redirect(landing(stores[0]));
  redirect(user.role === "SELLER" ? "/seller/setup" : "/account");
}
