import type { Feature } from "@deeix/core";

export type AdminNavGroup = "dashboard" | "configuration";

// All routes participate in capability checks. Grouped entries appear in the
// second level of navigation in this order.
export const ADMIN_SECTIONS = [
  { id: "statistics", label: "statistics", href: "/statistics", group: "dashboard" },
  { id: "logs", label: "logs", href: "/logs", group: "dashboard" },
  { id: "users", label: "accounts", href: "/users", group: "configuration", feature: "multiUser" },
  { id: "upstreams", label: "upstreams", href: "/upstreams", group: "configuration" },
  { id: "models", label: "models", href: "/models", group: "configuration" },
  { id: "billing", label: "billing", href: "/billing", group: "configuration" },
  { id: "login", label: "loginSettings", href: "/login", group: "configuration", feature: "identityProviders" },
  { id: "conversation", label: "conversationSettings", href: "/conversation", group: "configuration" },
  { id: "groups", href: "/groups", feature: "multiUser" },
  { id: "files", href: "/files" },
  { id: "announcements", href: "/announcements", feature: "announcements" },
] as const satisfies readonly { id: string; label?: string; href: string; group?: AdminNavGroup; feature?: Feature }[];

export type AdminSection = (typeof ADMIN_SECTIONS)[number]["id"];
type AdminSectionEntry = (typeof ADMIN_SECTIONS)[number];

export const DEFAULT_ADMIN_SECTION: AdminSection = "statistics";

/** The section that owns `pathname` under `basePath`, or null for none. */
export function resolveAdminSectionFromPath(pathname: string, basePath: string): AdminSectionEntry | null {
  const normalizedBasePath = basePath.replace(/\/$/, "");
  return (
    ADMIN_SECTIONS.find((entry) => {
      const href = `${normalizedBasePath}${entry.href}`;
      return pathname === href || pathname.startsWith(`${href}/`);
    }) ?? null
  );
}
