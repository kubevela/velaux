import { Button, Dialog, Loading } from '@alifd/next';
import { Link } from 'dva/router';
import * as yaml from 'js-yaml';
import React, { useEffect, useState } from 'react';

import type { Release, ReleaseConflict, ReleaseHub } from '@velaux/data';
import { acknowledgeConflict, getRelease, moveRelease } from '../../api/release';
import Permission from '../../components/Permission';
import { StatusBadge } from '../../components/StatusBadge';
import { ExperimentalTag } from '../../components/ExperimentalTag';
import { Translation } from '../../components/Translation';
import { momentDate } from '../../utils/common';
import { locale } from '../../utils/locale';
import { nextMove } from './next';
import { kindLabel } from './kind';
import { ReleaseProgress } from './Progress';
import { ReleaseStateBadge } from './State';
import './index.less';

const conflictKinds: Record<string, string> = {
  drift: 'Drift',
  'in-flight': 'Another rollout in flight',
  'wont-apply': "Won't apply",
};

// outcome is how a hub's apply went, or would go before its step is reached.
const outcome = (h: ReleaseHub) => {
  if (h.skipped) {
    return <StatusBadge tone="neutral" label="Skipped" />;
  }
  if (h.error) {
    return <StatusBadge tone="unhealthy" label={h.by ? 'Failed' : 'Would fail'} />;
  }
  const would = !h.applied;
  switch (h.result) {
    case 'created':
      return <StatusBadge tone="progressing" label={would ? 'Would create' : 'Created'} />;
    case 'changed':
      return <StatusBadge tone="progressing" label={would ? 'Would change' : 'Changed'} />;
    case 'unchanged':
      return <StatusBadge tone="healthy" label={would ? 'Already the same' : 'Unchanged'} />;
  }
  return <StatusBadge tone="neutral" label="Not checked" />;
};

// ReleaseDetail is one release: where it is on the path, what blocks it,
// and every hub's part, with its next move.
const ReleaseDetail = ({ id }: { id: string }) => {
  const [release, setRelease] = useState<Release>();
  const [busy, setBusy] = useState(false);
  const [showSpec, setShowSpec] = useState(false);

  const load = () => {
    getRelease(id).then((res) => res && setRelease(res));
  };
  useEffect(load, [id]);

  if (!release) {
    return <Loading visible style={{ width: '100%', minHeight: 200 }} />;
  }
  const next = nextMove(release);
  const run = (p: Promise<Release | undefined>) => {
    setBusy(true);
    p.then((res) => (res ? setRelease(res) : load())).finally(() => setBusy(false));
  };
  const go = () => {
    if (!next) {
      return;
    }
    const hubs = release.steps[next.step].hubs.filter((h) => !h.skipped).map((h) => h.hub);
    Dialog.confirm({
      type: 'confirm',
      title: `${next.label}?`,
      content: `${release.name} @ ${release.version} is applied to ${
        hubs.join(', ') || 'no hub'
      } as you. Each hub checks your rights there.`,
      onOk: () => run(moveRelease(release.id, next.move)),
      locale: locale().Dialog,
    });
  };
  const stop = () =>
    Dialog.confirm({
      type: 'alert',
      title: 'Stop this rollout?',
      content: 'It goes no further. Hubs it was applied to keep what they were given.',
      onOk: () => run(moveRelease(release.id, 'stop')),
      locale: locale().Dialog,
    });
  const stepName = (c: ReleaseConflict) => (c.step === -1 ? 'every step' : release.steps[c.step]?.name);

  return (
    <div className="release-detail">
      <div className="release-detail-head">
        <div>
          <Link to="/all/releases" className="releases-muted">
            <Translation>Rollouts</Translation>
          </Link>
          <h2>
            {release.name} <code className="releases-version">{release.version}</code>
            <ExperimentalTag />
          </h2>
          <div className="releases-muted">
            {kindLabel(release)} · {release.id} · staged by {release.stagedBy}
            {release.watch && ` from watch ${release.watch}`} {momentDate(release.createTime)} ·{' '}
            <Button text type="primary" onClick={() => setShowSpec(true)}>
              <Translation>View spec</Translation>
            </Button>
          </div>
        </div>
        <div className="release-detail-actions">
          <ReleaseStateBadge release={release} />
          {next && (
            <Permission request={{ resource: 'release:*', action: 'update' }} project="">
              <Button id="release-stop" warning disabled={busy} onClick={stop}>
                <Translation>Stop</Translation>
              </Button>
              <Button id="release-next" type="primary" disabled={busy || next.blockedBy.length > 0} onClick={go}>
                {next.label}
              </Button>
            </Permission>
          )}
        </div>
      </div>
      <ReleaseProgress release={release} />
      {next && next.blockedBy.length > 0 && (
        <p className="release-blocked">
          {next.blockedBy.length} conflict{next.blockedBy.length > 1 ? 's' : ''} to acknowledge before{' '}
          {next.label.toLowerCase()}.
        </p>
      )}

      {release.conflicts.length > 0 && (
        <section className="release-section">
          <h3>
            <Translation>Conflicts</Translation>
          </h3>
          <table className="release-table">
            <tbody>
              {release.conflicts.map((c) => (
                <tr key={c.id}>
                  <td>
                    <StatusBadge
                      tone={c.acknowledgedBy ? 'neutral' : 'suspended'}
                      label={conflictKinds[c.kind] || c.kind}
                    />
                  </td>
                  <td>
                    {c.hub || (c.kind === 'in-flight' ? <Link to={`/all/releases/${c.detail}`}>{c.detail}</Link> : '')}
                  </td>
                  <td className="releases-muted">{stepName(c)}</td>
                  <td>{c.kind === 'in-flight' ? 'Not yet done or stopped' : c.detail}</td>
                  <td className="release-ack">
                    {c.acknowledgedBy ? (
                      <span className="releases-muted">
                        Acknowledged by {c.acknowledgedBy} {momentDate(c.acknowledgedAt)}
                      </span>
                    ) : (
                      release.state !== 'done' &&
                      release.state !== 'stopped' && (
                        <Permission request={{ resource: 'release:*', action: 'update' }} project="">
                          <Button
                            size="small"
                            className="release-ack-button"
                            onClick={() => run(acknowledgeConflict(release.id, c.id))}
                          >
                            <Translation>Acknowledge</Translation>
                          </Button>
                        </Permission>
                      )
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}

      <section className="release-section">
        <h3>
          <Translation>Hubs</Translation>
        </h3>
        <table className="release-table">
          <thead>
            <tr>
              <th>
                <Translation>Step</Translation>
              </th>
              <th>
                <Translation>Hub</Translation>
              </th>
              <th>
                <Translation>Result</Translation>
              </th>
              <th>
                <Translation>Changes</Translation>
              </th>
            </tr>
          </thead>
          <tbody>
            {release.steps.map((s, i) =>
              (s.hubs.length ? s.hubs : [undefined]).map((h, j) => (
                <tr key={`${s.name}-${h ? h.hub : 'none'}`} className={j === 0 ? 'release-step-first' : ''}>
                  {j === 0 && (
                    <td rowSpan={Math.max(s.hubs.length, 1)} className="release-step-cell">
                      <strong>{s.name}</strong>
                      <div>
                        {s.labels.map((l) => (
                          <code key={l}>{l}</code>
                        ))}
                      </div>
                    </td>
                  )}
                  {h ? (
                    <>
                      <td className={h.skipped ? 'releases-muted' : ''}>{h.hub}</td>
                      <td>
                        {outcome(h)}
                        {h.by && <div className="releases-muted">by {h.by}</div>}
                      </td>
                      <td>
                        {h.skipped ? (
                          <span className="releases-muted">{h.skipped}</span>
                        ) : h.error ? (
                          <span className="release-error">{h.error}</span>
                        ) : (
                          (h.differs || []).map((p) => <code key={p}>{p}</code>)
                        )}
                      </td>
                    </>
                  ) : (
                    <td colSpan={3} className="releases-muted">
                      <Translation>No hub carries these labels</Translation>
                    </td>
                  )}
                </tr>
              ))
            )}
          </tbody>
        </table>
      </section>

      {showSpec && (
        <Dialog
          v2
          visible
          width={800}
          title={`${release.name} @ ${release.version}`}
          onClose={() => setShowSpec(false)}
          footer={false}
          locale={locale().Dialog}
        >
          <pre className="release-spec">{yaml.dump(release.spec || {}, { lineWidth: -1, noRefs: true })}</pre>
        </Dialog>
      )}
    </div>
  );
};

export default ReleaseDetail;
