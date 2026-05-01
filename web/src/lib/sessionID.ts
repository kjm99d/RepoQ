export function sessionID() {
  const key = "repoq_sid";
  let value = localStorage.getItem(key);
  if (!value) {
    value = crypto.randomUUID?.() ?? `${Date.now()}-${Math.random()}`;
    localStorage.setItem(key, value);
  }
  return value;
}
