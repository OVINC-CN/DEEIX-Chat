"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import { Fragment, useEffect, useRef } from "react";
import { ADMIN_SECTIONS, resolveAdminSectionFromPath } from "@/features/admin/model/admin-sections";
import { cn } from "@/lib/utils";
import { isSectionAvailable, useCapabilities } from "@/shared/capabilities";

export function AdminSidebar({ basePath }: { basePath: string }) {
  const t = useTranslations("adminUsers");
  const pathname = usePathname();
  const activeSection = resolveAdminSectionFromPath(pathname, basePath);
  const { flags } = useCapabilities();
  const sections = ADMIN_SECTIONS.filter((item) => "group" in item).filter((item) => isSectionAvailable(item, flags));
  const navRef = useRef<HTMLElement>(null);
  const activeRef = useRef<HTMLAnchorElement>(null);

  useEffect(() => {
    const nav = navRef.current;
    if (nav && nav.scrollWidth > nav.clientWidth) {
      activeRef.current?.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
  }, [activeSection, flags]);

  return (
    <aside className="w-full min-w-0 shrink-0 xl:w-48">
      <div className="space-y-2 xl:sticky xl:top-6 xl:space-y-4">
        <h1 className="px-1 text-lg font-semibold tracking-tight xl:flex xl:h-10 xl:items-center xl:px-3 xl:text-xl">
          {t("adminTitle")}
        </h1>
        <nav
          ref={navRef}
          aria-label={t("navigation.title")}
          className="flex items-center overflow-x-auto overscroll-x-contain [scrollbar-width:none] xl:flex-col xl:items-stretch xl:overflow-visible [&::-webkit-scrollbar]:hidden"
        >
          {(["dashboard", "configuration"] as const).map((group) => {
            const items = sections.filter((item) => item.group === group);
            if (!items.length) return null;
            return (
              <Fragment key={group}>
                <div aria-hidden="true" className="mx-2 h-5 w-px shrink-0 bg-border first:hidden xl:mx-3 xl:my-2 xl:h-px xl:w-auto" />
                <ul aria-label={t(`navigation.${group}`)} className="flex shrink-0 gap-1 xl:flex-col">
                  {items.map((item) => {
                    const active = activeSection?.id === item.id;
                    return (
                      <li key={item.id}>
                        <Link
                          ref={active ? activeRef : undefined}
                          href={`${basePath}${item.href}`}
                          prefetch={false}
                          aria-current={active ? "page" : undefined}
                          className={cn(
                            "flex h-10 items-center whitespace-nowrap rounded-md px-3 text-sm focus-visible:outline-ring focus-visible:-outline-offset-2 xl:h-9",
                            active
                              ? "bg-muted font-medium text-foreground"
                              : "text-muted-foreground hover:bg-muted/60 hover:text-foreground",
                          )}
                        >
                          {t(`sections.${item.label}`)}
                        </Link>
                      </li>
                    );
                  })}
                </ul>
              </Fragment>
            );
          })}
        </nav>
      </div>
    </aside>
  );
}
