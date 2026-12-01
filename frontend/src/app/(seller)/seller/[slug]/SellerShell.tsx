"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  BarChart3,
  Bell,
  CreditCard,
  ExternalLink,
  LayoutDashboard,
  Loader2,
  LogOut,
  Menu,
  Package,
  Paintbrush,
  Settings,
  ShoppingBag,
  Sparkles,
  Star,
  Store,
  Truck,
  type LucideIcon,
} from "lucide-react";
import * as DialogPrimitive from "@radix-ui/react-dialog";
import { authApi, type AuthUser } from "@/lib/api/auth";
import { sellerProducts } from "@/lib/api/products";
import { sellerOrders } from "@/lib/api/orders";
import { sellerCouriers } from "@/lib/api/couriers";
import { fetchPublicStore } from "@/lib/store-design/api";
import { qk } from "@/lib/query/keys";
import { useSellerNotifications } from "@/lib/query/notifications";
import { cn } from "@/lib/utils";
import {
  NotificationDrawer,
  OPEN_NOTIFICATIONS_EVENT,
} from "@/components/seller/NotificationDrawer";
import { useActiveMembership, useOwnerWorkspace } from "@/components/seller/store-workspace";
import { sections } from "@/lib/api/team";
import { MARKETPLACE_THEME } from "@/lib/marketplace-theme";

type NavItem = { href: string; label: string; icon: LucideIcon };

const isNotifications = (item: NavItem) => item.href.endsWith("/notifications");

/** Unread-count bubble on a nav icon. */
function Badge({ count }: { count: number }) {
  if (count <= 0) return null;
  return (
    <span className="absolute -right-0.5 -top-0.5 flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-primary px-1 text-[10px] font-bold leading-none text-white">
      {count > 9 ? "9+" : count}
    </span>
  );
}

const mainLinks = (slug: string): NavItem[] => [
  {
    href: `/seller/${slug}/dashboard`,
    label: "Dashboard",
    icon: LayoutDashboard,
  },
  { href: `/seller/${slug}/products`, label: "Products", icon: Package },
  { href: `/seller/${slug}/reviews`, label: "Reviews", icon: Star },
  { href: `/seller/${slug}/orders`, label: "Orders", icon: ShoppingBag },
  { href: `/seller/${slug}/couriers`, label: "Couriers", icon: Truck },
  {
    href: `/seller/${slug}/store-design`,
    label: "Store Design",
    icon: Paintbrush,
  },
  {
    href: `/seller/${slug}/try-the-look`,
    label: "Try the Look",
    icon: Sparkles,
  },
];

const moreLinks = (slug: string): NavItem[] => [
  {
    href: `/seller/${slug}/notifications`,
    label: "Notifications",
    icon: Bell,
  },
  { href: `/seller/${slug}/analytics`, label: "Analytics", icon: BarChart3 },
  {
    href: `/seller/${slug}/subscription`,
    label: "Subscription",
    icon: CreditCard,
  },
  { href: `/seller/${slug}/settings`, label: "Settings", icon: Settings },
];

function useSellerLinks(slug: string) {
  const owner = useOwnerWorkspace();
  const store = useActiveMembership();
  const main = mainLinks(slug);
  const more = moreLinks(slug);
  if (owner) return {main, more};
  const destinations = (store ? sections(store) : []).map(([section, label]) => ({
    href: `/seller/${slug}/${section}`, label, icon: Settings,
  }));
  const visible = (item: NavItem) => destinations.some(link => link.href === item.href);
  return {
    main: main.filter(visible),
    more: [...more.filter(visible), ...destinations.filter(link => link.href.includes("/settings/"))],
  };
}

function isActive(pathname: string, href: string, slug: string) {
  if (pathname === href) return true;
  if (href === `/seller/${slug}/dashboard`) return false;
  return pathname.startsWith(href);
}

/* ------------------------------------------------------------------ */
/* Animations (keyframes + reduced-motion handling)                    */
/* ------------------------------------------------------------------ */

const ANIMATION_CSS = `
@keyframes seller-fade-in {
  from { opacity: 0; }
  to   { opacity: 1; }
}
/* Opacity only: no movement, so nothing jumps while a page appears. */
.seller-page-enter,
.seller-fade-enter {
  animation: seller-fade-in 160ms ease-out backwards;
}
/* Loading skeletons wait a moment, so fast page changes never flash them. */
.seller-delay-in {
  animation: seller-fade-in 200ms ease-out 180ms backwards;
}
/* Keeps the page from shifting sideways when a scrollbar appears. */
html { scrollbar-gutter: stable; }
@media (prefers-reduced-motion: reduce) {
  .seller-page-enter,
  .seller-fade-enter,
  .seller-delay-in { animation: none; }
  .seller-pill { transition: none !important; }
}
`;

/** Re-mounts on every route change so the enter animation replays. */
function PageTransition({
  routeKey,
  fadeOnly,
  children,
}: {
  routeKey: string;
  fadeOnly?: boolean;
  children: React.ReactNode;
}) {
  return (
    <div
      key={routeKey}
      className={fadeOnly ? "seller-fade-enter" : "seller-page-enter"}
    >
      {children}
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* User menu (profile)                                                 */
/* ------------------------------------------------------------------ */

function UserMenu({
  name,
  email,
  slug,
  logoUrl,
  onLogout,
}: {
  name?: string | null;
  email: string;
  slug: string;
  logoUrl?: string;
  onLogout: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [imgFailed, setImgFailed] = useState(false);
  const owner = useOwnerWorkspace();
  const showLogo = !!logoUrl && !imgFailed;
  const initial = (name || email || "S").trim().charAt(0).toUpperCase();

  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label="Profile menu"
        title={name || email}
        className="flex h-11 w-11 items-center justify-center overflow-hidden rounded-full bg-primary text-sm font-semibold text-primary-foreground transition-colors duration-200 hover:bg-primary/90"
      >
        {showLogo ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={logoUrl}
            alt=""
            width={44}
            height={44}
            className="h-full w-full object-cover"
            onError={() => setImgFailed(true)}
          />
        ) : (
          initial
        )}
      </button>
      {open && (
        <>
          <button
            type="button"
            aria-label="Close menu"
            className="fixed inset-0 z-40 cursor-default"
            onClick={() => setOpen(false)}
          />
          {/* Opens to the right of the rail */}
          <div
            role="menu"
            className="seller-fade-enter absolute left-14 top-0 z-50 w-64 origin-top-left rounded-2xl border border-border bg-card p-2 shadow-lg"
          >
            <div className="rounded-xl bg-muted/50 px-3 py-2.5">
              <p className="truncate text-sm font-semibold">{name || email}</p>
              {name && (
                <p className="truncate text-xs text-muted-foreground">
                  {email}
                </p>
              )}
              <p className="mt-1 truncate text-xs font-medium text-primary">
                /store/{slug}
              </p>
            </div>
            <a
              href={`/store/${slug}`}
              target="_blank"
              rel="noopener noreferrer"
              className="mt-1 flex items-center gap-2 rounded-xl px-3 py-2.5 text-sm text-foreground transition hover:bg-muted"
            >
              <ExternalLink className="h-4 w-4" /> View store
            </a>
            <Link
              href={owner ? `/seller/${slug}/settings` : "/account"}
              onClick={() => setOpen(false)}
              className="flex items-center gap-2 rounded-xl px-3 py-2.5 text-sm text-foreground transition hover:bg-muted"
            >
              <Settings className="h-4 w-4" /> {owner ? "Settings" : "My account"}
            </Link>
            <button
              type="button"
              onClick={onLogout}
              className="flex w-full items-center gap-2 rounded-xl px-3 py-2.5 text-sm text-foreground transition hover:bg-muted"
            >
              <LogOut className="h-4 w-4" /> Log out
            </button>
          </div>
        </>
      )}
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Floating icon rail (left)                                           */
/* ------------------------------------------------------------------ */

function RailButton({
  item,
  active,
  onHover,
  onClick,
  badge = 0,
}: {
  item: NavItem;
  active: boolean;
  onHover?: (href: string) => void;
  /** When set, renders a button (opens a drawer) instead of a link. */
  onClick?: () => void;
  badge?: number;
}) {
  const className = cn(
    "relative flex h-11 w-11 items-center justify-center rounded-full transition-colors duration-200",
    active
      ? "bg-primary text-primary-foreground"
      : "text-muted-foreground hover:bg-muted hover:text-foreground",
  );
  const inner = (
    <>
      <item.icon className="h-[18px] w-[18px]" />
      <Badge count={badge} />
    </>
  );
  if (onClick) {
    return (
      <button
        type="button"
        title={item.label}
        aria-label={item.label}
        aria-haspopup="dialog"
        aria-expanded={active}
        onClick={onClick}
        className={className}
      >
        {inner}
      </button>
    );
  }
  return (
    <Link
      href={item.href}
      title={item.label}
      aria-label={item.label}
      aria-current={active ? "page" : undefined}
      onMouseEnter={() => onHover?.(item.href)}
      onFocus={() => onHover?.(item.href)}
      className={className}
    >
      {inner}
    </Link>
  );
}

function Rail({
  slug,
  name,
  email,
  logoUrl,
  pathname,
  unread,
  notifOpen,
  onOpenNotifications,
  onHover,
  onLogout,
}: {
  slug: string;
  name?: string | null;
  email: string;
  logoUrl?: string;
  pathname: string;
  unread: number;
  notifOpen: boolean;
  onOpenNotifications: () => void;
  onHover: (href: string) => void;
  onLogout: () => void;
}) {
  const links = useSellerLinks(slug);
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col items-center gap-1.5 rounded-2xl border border-border bg-card p-1.5">
        <UserMenu
          name={name}
          email={email}
          slug={slug}
          logoUrl={logoUrl}
          onLogout={onLogout}
        />
      </div>
      <div className="flex flex-col items-center gap-1.5 rounded-2xl border border-border bg-card p-1.5">
        {links.main.map((l) => (
          <RailButton
            key={l.href}
            item={l}
            active={!notifOpen && isActive(pathname, l.href, slug)}
            onHover={onHover}
          />
        ))}
      </div>
      <div className="flex flex-col items-center gap-1.5 rounded-2xl border border-border bg-card p-1.5">
        {links.more.map((l) => (
          <RailButton
            key={l.href}
            item={l}
            active={
              isNotifications(l)
                ? notifOpen
                : !notifOpen && isActive(pathname, l.href, slug)
            }
            onClick={isNotifications(l) ? onOpenNotifications : undefined}
            badge={isNotifications(l) ? unread : 0}
          />
        ))}
      </div>
      <div className="flex flex-col items-center gap-1.5 rounded-2xl border border-border bg-card p-1.5">
        <a
          href={`/store/${slug}`}
          target="_blank"
          rel="noopener noreferrer"
          title="View store"
          aria-label="View store"
          className="flex h-11 w-11 items-center justify-center rounded-full text-muted-foreground transition-colors duration-200 hover:bg-muted hover:text-foreground"
        >
          <ExternalLink className="h-[18px] w-[18px]" />
        </a>
        <button
          type="button"
          title="Log out"
          aria-label="Log out"
          onClick={onLogout}
          className="flex h-11 w-11 items-center justify-center rounded-full text-muted-foreground transition-colors duration-200 hover:bg-muted hover:text-foreground"
        >
          <LogOut className="h-[18px] w-[18px]" />
        </button>
      </div>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Mobile off-canvas menu (closes on tab click / route change)         */
/* ------------------------------------------------------------------ */

function MobileMenu({
  name,
  email,
  slug,
  pathname,
  unread,
  onOpenNotifications,
  onMenuOpen,
  onHover,
  onLogout,
}: {
  name?: string | null;
  email: string;
  slug: string;
  pathname: string;
  unread: number;
  onOpenNotifications: () => void;
  onMenuOpen?: () => void;
  onHover: (href: string) => void;
  onLogout: () => void;
}) {
  const links = useSellerLinks(slug);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const openMenu = () => {
      setOpen(true);
      onMenuOpen?.();
    };
    const closeMenu = () => setOpen(false);
    window.addEventListener("seller:open-menu", openMenu);
    window.addEventListener("seller:close-menu", closeMenu);
    return () => {
      window.removeEventListener("seller:open-menu", openMenu);
      window.removeEventListener("seller:close-menu", closeMenu);
    };
  }, []);

  // Safety net: close whenever the route changes (back button, redirects…).
  useEffect(() => {
    setOpen(false);
  }, [pathname]);

  const close = () => setOpen(false);

  return (
    <DialogPrimitive.Root
      modal={false}
      open={open}
      onOpenChange={(v) => {
        setOpen(v);
        if (v) onMenuOpen?.();
      }}
    >
      <DialogPrimitive.Trigger asChild>
        <button
          type="button"
          aria-label="Open menu"
          className="flex min-h-12 w-full flex-col items-center justify-center gap-1 rounded-xl text-[10px] font-medium text-muted-foreground hover:bg-muted lg:hidden"
        >
          <span className="relative">
            <Menu className="h-5 w-5" />
          </span>
          Menu
        </button>
      </DialogPrimitive.Trigger>
      <DialogPrimitive.Portal>
        {/* Backdrop stops above the bottom bar so the bar stays tappable. */}
        {open && (
          <div
            aria-hidden="true"
            onClick={close}
            className="fixed inset-x-0 top-0 bottom-[calc(3.5rem+env(safe-area-inset-bottom))] z-50 bg-black/50"
          />
        )}
        <DialogPrimitive.Content
          aria-describedby={undefined}
          onOpenAutoFocus={(e) => e.preventDefault()}
          onCloseAutoFocus={(e) => e.preventDefault()}
          onInteractOutside={(e) => {
            // Bottom-bar taps are navigation, not "outside".
            const t = e.target as HTMLElement | null;
            if (t?.closest('[aria-label="Seller navigation"]')) {
              e.preventDefault();
            }
          }}
          className="fixed left-0 top-0 bottom-[calc(3.5rem+env(safe-area-inset-bottom))] z-50 w-[min(85vw,320px)] border-r bg-background p-0 shadow-lg data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:slide-out-to-left data-[state=open]:slide-in-from-left data-[state=open]:duration-300 data-[state=closed]:duration-200 motion-reduce:animate-none"
        >
          <div className="flex h-full flex-col">
            <div className="border-b p-4">
              <DialogPrimitive.Title className="flex items-center gap-2 text-lg font-bold text-foreground">
                <Store className="h-5 w-5" /> Seller Hub
              </DialogPrimitive.Title>
              <p className="mt-2 truncate text-xs text-muted-foreground">
                {name || email} · /store/{slug}
              </p>
            </div>
            <nav className="flex-1 space-y-1 overflow-y-auto p-3">
              {[...links.main, ...links.more]
                .filter((l) => !isNotifications(l))
                .map((l) => {
                  const active = isActive(pathname, l.href, slug);
                  const itemClass = cn(
                    "flex w-full items-center gap-3 rounded-full px-4 py-3 text-left text-sm font-medium transition-colors duration-200",
                    active
                      ? "bg-primary text-primary-foreground"
                      : "text-muted-foreground hover:bg-muted",
                  );
                  const badge = isNotifications(l) && unread > 0 && (
                    <span className="ml-auto rounded-full bg-primary px-2 py-0.5 text-[10px] font-bold text-primary-foreground">
                      {unread > 9 ? "9+" : unread}
                    </span>
                  );
                  // Notifications: close this menu, then slide the drawer in.
                  if (isNotifications(l)) {
                    return (
                      <button
                        key={l.href}
                        type="button"
                        onClick={() => {
                          close();
                          window.setTimeout(onOpenNotifications, 200);
                        }}
                        className={cn(
                          itemClass,
                          "bg-transparent text-muted-foreground hover:bg-muted",
                        )}
                      >
                        <l.icon className="h-4 w-4" />
                        {l.label}
                        {badge}
                      </button>
                    );
                  }
                  return (
                    <Link
                      key={l.href}
                      href={l.href}
                      aria-current={active ? "page" : undefined}
                      onClick={close}
                      onMouseEnter={() => onHover(l.href)}
                      className={itemClass}
                    >
                      <l.icon className="h-4 w-4" />
                      {l.label}
                    </Link>
                  );
                })}
            </nav>
            <div className="border-t p-3">
              <button
                type="button"
                onClick={() => {
                  close();
                  onLogout();
                }}
                className="flex w-full items-center gap-3 rounded-full px-4 py-3 text-sm font-medium text-foreground transition hover:bg-muted"
              >
                <LogOut className="h-4 w-4" /> Log Out
              </button>
            </div>
          </div>
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  );
}

/* ------------------------------------------------------------------ */
/* Layout                                                              */
/* ------------------------------------------------------------------ */

/**
 * Seller dashboard chrome. The server layout (./layout.tsx) has already
 * verified the session, role and shop address and passes the user in, so this
 * renders immediately. The client checks below stay as a fallback for a
 * session that ends while the page is open (logout in another tab, expiry).
 */
export function SellerShell({
  children,
  initialMe,
}: {
  children: React.ReactNode;
  initialMe: AuthUser;
}) {
  const membership = useActiveMembership();
  const storeSlug = membership?.slug ?? "";
  const owner = useOwnerWorkspace();
  const links = useSellerLinks(storeSlug);
  const pathname = usePathname();
  const router = useRouter();
  const qc = useQueryClient();
  const [notifOpen, setNotifOpen] = useState(false);

  const { data: me, isLoading } = useQuery({
    queryKey: qk.auth.me,
    queryFn: authApi.me,
    initialData: initialMe,
    retry: false,
    staleTime: 30_000,
  });

  // Store logo for the profile avatar (shares the cache with the storefront).
  const { data: store } = useQuery({
    queryKey: ["public-store", storeSlug],
    queryFn: () => fetchPublicStore(storeSlug),
    enabled: !!storeSlug,
    staleTime: 60_000,
    retry: false,
  });
  // The owner's own picture (Settings > Personal information) wins; the store
  // logo is the fallback for sellers who have not set one.
  const logoUrl = me?.avatarUrl || store?.design?.logoUrl || undefined;

  // Fallback redirects for a session that ends mid-visit.
  useEffect(() => {
    if (isLoading) return;

    if (!me || me.id !== initialMe.id) {
      router.replace(
        `/login?next=${encodeURIComponent(
          pathname || `/seller/${storeSlug}/dashboard`,
        )}`,
      );
      return;
    }
  }, [me, initialMe.id, isLoading, storeSlug, pathname, router]);

  const ready = !isLoading && me?.id === initialMe.id && !!storeSlug;

  // Close the drawer when a bottom-bar tab (or any link) changes the page.
  useEffect(() => {
    setNotifOpen(false);
  }, [pathname]);

  // Any seller page (e.g. a dashboard banner) can ask for the drawer.
  useEffect(() => {
    if (!owner) return;
    const open = () => setNotifOpen(true);
    window.addEventListener(OPEN_NOTIFICATIONS_EVENT, open);
    return () => window.removeEventListener(OPEN_NOTIFICATIONS_EVENT, open);
  }, [owner]);

  // Menus and dialogs render in a portal outside this wrapper, so the website
  // colours also go on <body> while the seller area is open.
  useEffect(() => {
    const tokens = MARKETPLACE_THEME.split(" ").filter(Boolean);
    document.body.classList.add(...tokens);
    return () => document.body.classList.remove(...tokens);
  }, []);

  // Unread admin messages: blue bubble on the Notifications icon.
  const { data: notif } = useSellerNotifications(ready && owner);
  const unread = notif?.unread ?? 0;

  if (!ready || !me) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background text-sm text-muted-foreground">
        <Loader2 className="mr-2 h-4 w-4 animate-spin" /> Loading your
        dashboard…
      </div>
    );
  }

  // Prefetch the likely destination when the user hovers a nav link.
  const prefetch = (href: string) => {
    if (!owner) return;
    if (href.endsWith("/dashboard")) {
      qc.prefetchQuery({
        staleTime: 30_000,
        queryKey: qk.seller.stats(),
        queryFn: () => sellerOrders.stats(),
      });
      qc.prefetchQuery({
        staleTime: 30_000,
        queryKey: qk.seller.orders.list("all"),
        queryFn: () => sellerOrders.list({ status: "all", limit: 100 }),
      });
    } else if (href.endsWith("/products")) {
      qc.prefetchQuery({
        staleTime: 30_000,
        queryKey: qk.seller.products.list(),
        queryFn: sellerProducts.list,
      });
    } else if (href.endsWith("/orders")) {
      qc.prefetchQuery({
        staleTime: 30_000,
        queryKey: qk.seller.orders.list("all"),
        queryFn: () => sellerOrders.list({ status: "all", limit: 100 }),
      });
      // The orders page needs the connected couriers for its Ship buttons.
      qc.prefetchQuery({
        staleTime: 30_000,
        queryKey: qk.seller.couriers.list(),
        queryFn: sellerCouriers.list,
      });
    } else if (href.endsWith("/couriers")) {
      qc.prefetchQuery({
        staleTime: 30_000,
        queryKey: qk.seller.couriers.list(),
        queryFn: sellerCouriers.list,
      });
    }
  };

  const handleLogout = async () => {
    try {
      await authApi.logout();
    } finally {
      // Clear all cached data so the next user doesn't see the previous one's
      // products, orders, or stats.
      qc.clear();
      router.push("/login");
      router.refresh();
    }
  };

  // The designer opens the shared menu from its own toolbar.
  const isDesigner = pathname.startsWith(`/seller/${storeSlug}/store-design`);

  return (
    <div
      className={cn(
        "min-h-screen text-foreground",
        pathname === `/seller/${storeSlug}/reviews` ||
          pathname.startsWith(`/seller/${storeSlug}/settings`)
          ? "bg-white"
          : "bg-muted",
        MARKETPLACE_THEME,
      )}
    >
      <style>{ANIMATION_CSS}</style>

      <div className="fixed inset-y-0 left-0 z-50 hidden w-[120px] items-center justify-center pl-[36px] lg:flex">
        <Rail
          slug={storeSlug}
          name={me.name}
          email={me.email}
          logoUrl={logoUrl}
          pathname={pathname}
          unread={unread}
          notifOpen={notifOpen}
          onOpenNotifications={() => setNotifOpen(true)}
          onHover={prefetch}
          onLogout={handleLogout}
        />
      </div>

      <nav
        aria-label="Seller navigation"
        className={cn(
          "fixed inset-x-0 bottom-0 z-40 grid auto-cols-fr grid-flow-col border-t bg-card px-2 pt-1 pb-[max(0.25rem,env(safe-area-inset-bottom))] lg:hidden",
        )}
      >
        {(["Dashboard", "Products", "Orders"] as const).map((label) => {
          const link = links.main.find((l) => l.label === label);
          if (!link) return null;
          const active = !notifOpen && isActive(pathname, link.href, storeSlug);
          return (
            <Link
              key={link.href}
              href={link.href}
              aria-current={active ? "page" : undefined}
              onMouseEnter={() => prefetch(link.href)}
              className={cn(
                "flex min-h-12 min-w-0 flex-col items-center justify-center gap-1 rounded-xl text-[10px] font-medium transition-colors duration-200",
                active
                  ? "bg-primary text-primary-foreground"
                  : "text-muted-foreground",
              )}
            >
              <link.icon className="h-5 w-5" />
              <span className="truncate">{link.label}</span>
            </Link>
          );
        })}
        {owner && <button
          type="button"
          aria-haspopup="dialog"
          aria-expanded={notifOpen}
          onClick={() => {
            window.dispatchEvent(new Event("seller:close-menu"));
            setNotifOpen((v) => !v);
          }}
          className={cn(
            "flex min-h-12 min-w-0 flex-col items-center justify-center gap-1 rounded-xl text-[10px] font-medium transition-colors duration-200",
            notifOpen
              ? "bg-primary text-primary-foreground"
              : "text-muted-foreground",
          )}
        >
          <span className="relative">
            <Bell className="h-5 w-5" />
            <Badge count={unread} />
          </span>
          <span className="truncate">Notifications</span>
        </button>}
        <MobileMenu
          name={me.name}
          email={me.email}
          slug={storeSlug}
          pathname={pathname}
          unread={unread}
          onOpenNotifications={() => setNotifOpen(true)}
          onMenuOpen={() => setNotifOpen(false)}
          onHover={prefetch}
          onLogout={handleLogout}
        />
      </nav>

      {owner && <NotificationDrawer open={notifOpen} onOpenChange={setNotifOpen} />}

      <div className="px-2 pt-2 sm:px-4 sm:pt-4 lg:pl-[136px] lg:pr-6">
        {isDesigner ? (
          <PageTransition routeKey={pathname} fadeOnly>
            {children}
          </PageTransition>
        ) : (
          <main className="min-w-0 px-2 pb-[calc(5rem+env(safe-area-inset-bottom))] pt-3 sm:px-4 md:px-6 lg:pb-10 lg:pt-5">
            <PageTransition routeKey={pathname}>{children}</PageTransition>
          </main>
        )}
      </div>
    </div>
  );
}
