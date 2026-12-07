/**
 * sendTelemetry sends the usage data with post and then calls sent, whether
 * the server took it or not: a server that cannot be reached is asked again
 * only when sent's back-off is up, and its failure is never left uncaught.
 */
export function sendTelemetry(post: () => Promise<unknown>, sent: () => void): Promise<void> {
  return post()
    .catch(() => undefined)
    .then(() => sent());
}

/** telemetryVersion is VelaUX's version and the commit it was built from, as velaVersion/gitVersion. */
export const telemetryVersion = (velaVersion?: string, gitVersion?: string) =>
  `${velaVersion || ''}/${gitVersion || ''}`;
