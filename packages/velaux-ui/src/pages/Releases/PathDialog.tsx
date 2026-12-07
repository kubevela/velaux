import { Button, Dialog, Input, Select } from '@alifd/next';
import React, { useEffect, useMemo, useState } from 'react';
import { AiOutlineDelete } from 'react-icons/ai';

import type { Hub, ReleaseStep } from '@velaux/data';
import { listHubs } from '../../api/hub';
import { updateReleasePath } from '../../api/release';
import { Translation } from '../../components/Translation';
import { locale } from '../../utils/locale';

type Props = {
  path: ReleaseStep[];
  onClose: () => void;
  onSaved: (path: ReleaseStep[]) => void;
};

// PathDialog edits the portal's release path: ordered steps, each a set of
// hub labels.
export const PathDialog = (props: Props) => {
  const [steps, setSteps] = useState<ReleaseStep[]>(props.path.length ? props.path : [{ name: '', labels: [] }]);
  const [hubs, setHubs] = useState<Hub[]>([]);
  useEffect(() => {
    listHubs().then((res) => res && setHubs(res.hubs || []));
  }, []);
  const choices = useMemo(() => {
    const seen = new Set<string>();
    hubs.forEach((h) => Object.entries(h.labels || {}).forEach(([k, v]) => seen.add(`${k}=${v}`)));
    return Array.from(seen).sort();
  }, [hubs]);
  // takes is the hubs step i takes: those carrying its labels that no earlier step took.
  const takes = (i: number) =>
    hubs.filter((h) => {
      const carries = (s: ReleaseStep) =>
        s.labels.length > 0 &&
        s.labels.every((l) => {
          const [k, v] = l.split('=');
          return (h.labels || {})[k] === v;
        });
      return carries(steps[i]) && !steps.slice(0, i).some(carries);
    });
  const set = (i: number, change: Partial<ReleaseStep>) => setSteps(steps.map((s, k) => (k === i ? { ...s, ...change } : s)));

  const save = () => updateReleasePath(steps).then((res) => res && props.onSaved(res.releasePath || []));

  return (
    <Dialog
      v2
      visible
      width={820}
      title="Rollout path"
      onClose={props.onClose}
      locale={locale().Dialog}
      footer={
        <Button id="save-path" type="primary" onClick={save}>
          <Translation>Save</Translation>
        </Button>
      }
    >
      <p className="releases-muted">
        Every rollout goes along these steps in order. A hub goes in the first step whose labels it carries; a hub in
        none is never rolled out to.
      </p>
      {steps.map((s, i) => (
        <div className="path-step-edit" key={i}>
          <span className="path-step-number">{i + 1}</span>
          <Input
            aria-label={`Step ${i + 1} name`}
            placeholder="Name, such as staging"
            value={s.name}
            onChange={(v: string) => set(i, { name: v })}
            style={{ width: 160 }}
          />
          <Select
            mode="tag"
            aria-label={`Step ${i + 1} hub labels`}
            placeholder="Hub labels, such as env=staging"
            locale={locale().Select}
            dataSource={choices}
            value={s.labels}
            onChange={(labels: string[]) => set(i, { labels })}
            style={{ flex: 1 }}
          />
          <span className="path-step-hubs">{takes(i).map((h) => h.alias || h.name).join(', ') || 'no hub'}</span>
          <Button text aria-label="Remove step" onClick={() => setSteps(steps.filter((_, k) => k !== i))}>
            <AiOutlineDelete />
          </Button>
        </div>
      ))}
      <Button className="path-add-step" onClick={() => setSteps([...steps, { name: '', labels: [] }])}>
        <Translation>Add step</Translation>
      </Button>
    </Dialog>
  );
};
