import { describe, expect, it } from "vitest"
import { mount } from "@vue/test-utils"
import FormField from "../../../components/common/forms/FormField.vue"
import ToggleField from "../../../components/common/forms/ToggleField.vue"
import { INLINE_HINT_MAX } from "../../../constants/labels"

// One rule for every field: a short hint (a unit, a range) shows under the field; a longer one is an (i) beside the label.
const SHORT = "1 to 10."
const LONG = "Takes over when the primary is offline or fails, so a request still gets an answer."

describe("FormField hint", () => {
  const field = (props: Record<string, unknown>) =>
    mount(FormField, { props: { label: "Fallback", ...props }, slots: { default: '<input id="x" />' } })

  it("shows a short hint under the field", () => {
    const w = field({ hint: SHORT })
    expect(w.find("[data-test=info-tip]").exists()).toBe(false)
    expect(w.find("p").classes()).not.toContain("sr-only")
  })

  it("moves a long hint behind an (i) and keeps it for a screen reader", () => {
    expect(LONG.length).toBeGreaterThan(INLINE_HINT_MAX)
    const w = field({ hint: LONG })
    expect(w.find("[data-test=info-tip-button]").attributes("aria-label")).toBe("More information")
    expect(w.find("p").classes()).toContain("sr-only")
    expect(w.text()).toContain(LONG)
  })

  it("always shows an error, even beside a long hint", () => {
    const w = field({ hint: LONG, error: "Required." })
    expect(w.find("[data-test=info-tip]").exists()).toBe(false)
    expect(w.find("[role=alert]").text()).toBe("Required.")
  })
})

describe("ToggleField hint", () => {
  it("keeps a short hint and tips a long one", () => {
    const short = mount(ToggleField, { props: { modelValue: false, label: "On", hint: SHORT } })
    expect(short.find("[data-test=info-tip]").exists()).toBe(false)
    const long = mount(ToggleField, { props: { modelValue: false, label: "On", hint: LONG } })
    expect(long.find("[data-test=info-tip-button]").attributes("aria-label")).toBe("More information")
  })
})
