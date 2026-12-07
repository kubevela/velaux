import { Radio } from '@alifd/next';
import React, { useEffect, useState } from 'react';

import { getAddonsList } from '../../api/addons';
import kubevelaLogo from '../../assets/KubeVela-01.svg';
import { installOption } from '../../utils/installWith';
import './index.less';

type Props = {
  value?: string;
  onChange?: (value: string) => void;
  disabled?: boolean;
  options?: { label: string; value: string }[];
};

let addonIcons: Promise<Record<string, string>> | undefined;

// loadAddonIcons reads each addon's icon once per page load.
function loadAddonIcons(): Promise<Record<string, string>> {
  if (!addonIcons) {
    addonIcons = getAddonsList({})
      .then((res: { addons?: { name: string; icon?: string }[] }) => {
        const icons: Record<string, string> = {};
        (res?.addons || []).forEach((a) => {
          if (a.icon && a.icon.startsWith('https://')) {
            icons[a.name] = a.icon;
          }
        });
        return icons;
      })
      .catch(() => ({}));
  }
  return addonIcons;
}

// InstallWithChoice shows an addon's installWith options as buttons, each with
// the logo of what installs the chart.
export const InstallWithChoice = (props: Props) => {
  const [icons, setIcons] = useState<Record<string, string>>({});
  useEffect(() => {
    let live = true;
    loadAddonIcons().then((i) => live && setIcons(i));
    return () => {
      live = false;
    };
  }, []);
  return (
    <Radio.Group
      shape="button"
      className="install-with"
      value={props.value}
      disabled={props.disabled}
      onChange={(v) => props.onChange?.(v as string)}
    >
      {(props.options || []).map((o) => {
        const opt = installOption(String(o.value), String(o.label), icons);
        const logo = opt.kubevela ? kubevelaLogo : opt.icon;
        return (
          <Radio key={opt.value} value={opt.value}>
            <span className="install-with-option">
              {logo && <img src={logo} alt="" />}
              {opt.label}
            </span>
          </Radio>
        );
      })}
    </Radio.Group>
  );
};
