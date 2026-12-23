import type { InjectionKey, Ref } from "vue"
import type { NavId } from "../types/routes"

/** Unread counts per destination, from the shell to a page that draws the menu itself (the phone's Assistant page, whose menu holds it all). */
export const NAV_BADGES: InjectionKey<Readonly<Ref<Partial<Record<NavId, number>>>>> = Symbol("nav-badges")
