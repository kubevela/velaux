import { assert } from 'chai';

import { sendTelemetry, telemetryVersion } from '../telemetry';

describe('telemetry', () => {
  it('is sent once a day, whether or not the server takes it', async () => {
    let sent = 0;
    await sendTelemetry(
      () => Promise.reject(new Error('getaddrinfo ENOTFOUND telemetry.kubevela.net')),
      () => sent++
    );
    assert.equal(sent, 1, 'a server that cannot be reached is not asked again until tomorrow');
    await sendTelemetry(
      () => Promise.resolve({ status: 200 }),
      () => sent++
    );
    assert.equal(sent, 2);
  });

  it("names VelaUX's version and the commit it was built from", () => {
    assert.equal(telemetryVersion('v1.12.0', 'abc123'), 'v1.12.0/abc123');
    assert.equal(telemetryVersion(undefined, undefined), '/');
  });
});
