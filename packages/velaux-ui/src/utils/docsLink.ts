// docsLink is the page a +ui:docs hint names, when it is one a link may open:
// http or https only.
export function docsLink(url?: string): string | undefined {
  if (!url || !/^https?:\/\/\S+$/.test(url)) {
    return undefined;
  }
  return url;
}
