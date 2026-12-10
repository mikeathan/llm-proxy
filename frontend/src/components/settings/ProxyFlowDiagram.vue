<script setup lang="ts">
// The picture of what "a TLS front end" means: the browser talks https to a proxy, the proxy talks plain http to this app on
// the same machine, and the app is told which proxy to believe. Drawn with the page's own tokens so it follows every theme,
// and stacked top to bottom on a phone, left to right from a tablet up.
defineProps<{ port: string }>()
</script>

<template>
  <figure class="m-0" data-test="proxy-diagram">
    <ol class="m-0 flex list-none flex-col items-stretch gap-1 p-0 sm:flex-row sm:items-center">
      <li class="flex-1 rounded-[var(--radius-md)] border border-hairline bg-surface p-3 text-center">
        <p class="m-0 text-[length:var(--text-small)] font-semibold text-primary">Your browser</p>
        <p class="m-0 text-[length:var(--text-micro)] text-muted">phone or laptop</p>
      </li>
      <li aria-hidden="true" class="flex flex-col items-center justify-center text-state-success sm:flex-row">
        <span class="text-[length:var(--text-micro)] font-semibold">https · encrypted</span>
        <svg viewBox="0 0 24 24" class="h-6 w-6 rotate-90 sm:rotate-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14M13 6l6 6-6 6" /></svg>
      </li>
      <li class="flex-1 rounded-[var(--radius-md)] border border-state-success/50 bg-surface p-3 text-center">
        <p class="m-0 text-[length:var(--text-small)] font-semibold text-primary">Proxy</p>
        <p class="m-0 text-[length:var(--text-micro)] text-muted">Caddy · Tailscale · nginx</p>
      </li>
      <li aria-hidden="true" class="flex flex-col items-center justify-center text-muted sm:flex-row">
        <span class="text-[length:var(--text-micro)]">plain http, same machine</span>
        <svg viewBox="0 0 24 24" class="h-6 w-6 rotate-90 sm:rotate-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14M13 6l6 6-6 6" /></svg>
      </li>
      <li class="flex-1 rounded-[var(--radius-md)] border border-hairline bg-surface p-3 text-center">
        <p class="m-0 text-[length:var(--text-small)] font-semibold text-primary">This app</p>
        <p class="m-0 font-mono text-[length:var(--text-micro)] text-muted">127.0.0.1:{{ port }}</p>
      </li>
    </ol>
    <figcaption class="mt-2 text-[length:var(--text-small)] text-muted">
      The proxy adds the lock. The app only believes the proxy’s “this was https” note when the proxy’s address is on its trusted list, which is the step this page does for you.
    </figcaption>
  </figure>
</template>
