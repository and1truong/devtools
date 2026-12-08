// The forms in which text is compared (gap G11 item 4). The searches of the
// session list and of the artifact list share them.

/**
 * What a search compares, on both sides: lowercase, composed, without accents,
 * and đ as d, so that "bao cao" finds "Báo cáo" however it is written.
 */
export function fold(text: string): string {
  // Decomposed, the accents are marks of their own. đ has none to take off.
  return text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replace(/đ/g, "d").normalize("NFC");
}

/** Whether the text of a search box searches: spaces alone do not. */
export const isSearch = (text: string): boolean => text.trim() !== "";

/**
 * Equal for two spellings of one tag: composed or decomposed, in any case.
 * Accents count: "báo" and "bao" are two tags.
 */
export function tagKey(tag: string): string {
  return tag.trim().normalize("NFC").toLowerCase().normalize("NFC");
}
