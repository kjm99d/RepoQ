import type { User } from "../types";

export function userInitial(user: Pick<User, "display_name" | "username">) {
  const name = (user.display_name || user.username || "?").trim();
  return name.slice(0, 1).toUpperCase();
}
