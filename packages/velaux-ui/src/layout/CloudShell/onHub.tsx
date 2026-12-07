import { Dialog, Message } from '@alifd/next';

import { rootGet } from '../../api/request';
import i18n from '../../i18n';
import { hubName, hubOwnPage } from '../../utils/hubBase';
import { locale } from '../../utils/locale';

/**
 * openCloudShellOnHub offers to open the page on the hub's own VelaUX, where
 * Cloud Shell runs: the Global Portal does not carry its terminal.
 */
export function openCloudShellOnHub(): Promise<void> {
  const name = hubName();
  return rootGet(`/api/v1/hubs/${encodeURIComponent(name)}`).then(
    (hub: { alias?: string; url?: string } | undefined) => {
      if (!hub) {
        return;
      }
      if (!hub.url) {
        Message.error(i18n.t('This hub has no address to open').toString());
        return;
      }
      const shown = hub.alias || name;
      Dialog.confirm({
        type: 'confirm',
        title: i18n.t('Cloud Shell runs on the hub').toString(),
        content: i18n
          .t('Cloud Shell opens on {{hub}} itself, not through the Global Portal. You may need to sign in there.', {
            hub: shown,
          })
          .toString(),
        onOk: () => {
          window.open(hubOwnPage(hub.url!), '_blank', 'noopener');
        },
        locale: { ...locale().Dialog, ok: i18n.t('Open {{hub}}', { hub: shown }).toString() },
      });
    }
  );
}
