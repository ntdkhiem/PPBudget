export function activeNavHref(pathname: string, items: readonly { href: string }[]) {
  let active: string | undefined;
  for (const { href } of items) {
    if (pathname === href) return href;
    if (href !== "/" && pathname.startsWith(href + "/") && href.length > (active?.length ?? 0)) {
      active = href;
    }
  }
  return active;
}
