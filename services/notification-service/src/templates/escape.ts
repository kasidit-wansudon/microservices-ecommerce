const ENTITIES: Record<string, string> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
};

/**
 * Returns a copy in which every string is safe inside HTML. Names, addresses and
 * product names come from users, so the templates only ever see the copy.
 */
export function escapeHtml<T>(value: T): T {
  if (typeof value === 'string') {
    return value.replace(/[&<>"']/g, (char) => ENTITIES[char]) as T;
  }
  if (Array.isArray(value)) {
    return value.map(escapeHtml) as T;
  }
  if (value !== null && typeof value === 'object') {
    return Object.fromEntries(
      Object.entries(value).map(([key, entry]) => [key, escapeHtml(entry)])
    ) as T;
  }
  return value;
}
