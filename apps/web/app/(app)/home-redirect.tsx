"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

export function HomeRedirect() {
  const router = useRouter();

  // Keep the root layout and its blocking stylesheets in the exported index.html.
  useEffect(() => {
    router.replace("/chat");
  }, [router]);

  return null;
}
