// How every Lab spec starts its browser. The frame is let reach the dev server, and the graphics chip draws where there is one: a world drawn by the
// processor alone takes some three times as long, and specs ran out of time beside each other. Where there is none, the flags are passed over.
export const LAB_BROWSER = {
  args: [
    '--disable-features=LocalNetworkAccessChecks,LocalNetworkAccessChecksWebRTC,BlockInsecurePrivateNetworkRequests,PrivateNetworkAccessSendPreflights',
    '--use-gl=angle', '--use-angle=gl-egl', '--enable-gpu', '--ignore-gpu-blocklist',
  ],
}
