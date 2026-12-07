import { Button, Checkbox, Dialog, Input, Message, Radio, Select, Table } from '@alifd/next';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { AiOutlineArrowDown, AiOutlineArrowUp, AiOutlineDelete, AiOutlineEdit, AiOutlineStop } from 'react-icons/ai';

import type {
  ClaimMatch,
  MachineAccess,
  PermissionAction,
  PermissionSet,
  TokenIntegration,
  TokenRule,
  TokenTestResult,
  User,
} from '@velaux/data';
import {
  createTokenIntegration,
  deleteTokenIntegration,
  getMachineAccess,
  listTokenIntegrations,
  testToken,
  updateMachineAccess,
  updateTokenIntegration,
} from '../../api/token_integration';
import { listPermissionSets } from '../../api/permission_set';
import { getUserList } from '../../api/users';
import { ListTitle } from '../../components/ListTitle';
import Permission from '../../components/Permission';
import { RowAction } from '../../components/RowAction';
import { StatusBadge } from '../../components/StatusBadge';
import { Translation } from '../../components/Translation';
import { momentDate } from '../../utils/common';
import { isPortalRoot, whenServerMode } from '../../utils/hubBase';
import { locale } from '../../utils/locale';
import { RulesField } from '../../components/RulesField';
import { ruleChoices } from '../../components/RulesField/choices';
import { fromDrafts, toDraft } from '../../components/RuleEditor/rules';
import { heldToText, keySetChoices } from '../ServiceKeys/permissions';

import './index.less';

const noTime = '0001-01-01T00:00:00Z';

// kinds is each type of integration: what it is called, where its tokens
// usually come from, and the claims worth matching on.
const kinds: Record<string, { label: string; issuer: string; audience: string; claims: string[]; help: string }> = {
  github: {
    label: 'GitHub Actions',
    issuer: 'https://token.actions.githubusercontent.com',
    audience: 'api://velaux',
    claims: ['repository', 'repository_owner', 'ref', 'environment', 'workflow', 'job_workflow_ref', 'sub'],
    help: 'A job asks GitHub for a token with this audience; give the job id-token write permission.',
  },
  okta: {
    label: 'Okta',
    issuer: 'https://acme.okta.com/oauth2/default',
    audience: 'api://velaux',
    claims: ['cid', 'sub', 'scp'],
    help: "An API service app gets a token from this authorization server with client credentials, best with a key pair. Match on cid, the app's client ID.",
  },
  kubernetes: {
    label: 'Kubernetes',
    issuer: 'https://kubernetes.default.svc.cluster.local',
    audience: 'velaux',
    claims: ['sub'],
    help: "A pod's projected ServiceAccount token. Match sub, such as system:serviceaccount:ci:deployer. Give the JWKS URL and CA where the issuer is not reachable from VelaUX.",
  },
  oidc: {
    label: 'Other OIDC',
    issuer: 'https://idp.example.com',
    audience: 'velaux',
    claims: ['sub', 'azp', 'client_id'],
    help: 'Any issuer that publishes its signing keys by OIDC discovery or at a JWKS URL.',
  },
};

const opLabels: Record<string, string> = { equals: 'equals', prefix: 'starts with', glob: 'matches glob' };

const timeOf = (t?: string) => (t && t !== noTime ? t : undefined);

const ruleClaims = (r: TokenRule) => (
  <div>
    {r.claims.map((c, i) => (
      <code key={i} className="ti-claim">
        <b>{c.claim}</b> {opLabels[c.op] || c.op} {c.value}
      </code>
    ))}
  </div>
);

type RuleDraft = { index: number; rule: TokenRule };

const blankRule = (type: string): TokenRule => ({
  claims: [{ claim: kinds[type]?.claims[0] || 'sub', op: 'equals', value: '' }],
  account: '',
  permissions: ['applications-read'],
});

// TokenIntegrations is the providers machines sign in with, each with rules
// saying which tokens act as which service account.
const TokenIntegrations = () => {
  const [portal, setPortal] = useState(false);
  const [items, setItems] = useState<TokenIntegration[]>([]);
  const [loading, setLoading] = useState(false);
  const [selected, setSelected] = useState<string>();
  const [access, setAccess] = useState<MachineAccess>({ personalKeysOff: false, serviceKeysOff: false, globs: false });
  const [accounts, setAccounts] = useState<User[]>([]);
  const [people, setPeople] = useState<User[]>([]);
  const [sets, setSets] = useState<PermissionSet[]>([]);
  const [actions, setActions] = useState<PermissionAction[]>([]);
  const [projects, setProjects] = useState<string[]>([]);
  const [editing, setEditing] = useState<{ isNew: boolean; value: TokenIntegration }>();
  const [rule, setRule] = useState<RuleDraft>();
  const [token, setToken] = useState('');
  const [result, setResult] = useState<TokenTestResult>();

  const load = useCallback(() => {
    setLoading(true);
    listTokenIntegrations()
      .then((res) => {
        const list = (res && res.integrations) || [];
        setItems(list);
        setSelected((s) => (s && list.some((i) => i.name === s) ? s : list[0]?.name));
      })
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    load();
    whenServerMode().then(() => setPortal(isPortalRoot()));
    getMachineAccess().then((res) => res && setAccess(res));
    listPermissionSets().then((res) => res && setSets(res.permissionSets || []));
    ruleChoices().then(({ known, projects }) => {
      setActions(known);
      setProjects(projects);
    });
    getUserList({ name: '', page: 1, pageSize: 100 }).then((res: { users?: User[] }) => {
      const users = (res && res.users) || [];
      setAccounts(users.filter((u) => u.service && !u.fromPortal));
      setPeople(users.filter((u) => !u.service));
    });
  }, [load]);

  const current = useMemo(() => items.find((i) => i.name === selected), [items, selected]);

  const saveAccess = (next: MachineAccess) =>
    updateMachineAccess(next).then((res) => {
      if (res) {
        setAccess(res);
        Message.success('Saved');
      }
    });

  // save replaces an integration, its rules included, and shows it as saved.
  const save = (next: TokenIntegration, isNew = false) =>
    (isNew ? createTokenIntegration(next) : updateTokenIntegration(next)).then((res) => {
      if (res) {
        setItems((list) => (isNew ? [...list, res] : list.map((i) => (i.name === res.name ? res : i))));
        setSelected(res.name);
        return true;
      }
      return false;
    });

  const remove = (i: TokenIntegration) =>
    Dialog.confirm({
      content: `Delete ${i.alias || i.name}? Machines signing in with its tokens are refused from now on.`,
      onOk: () =>
        deleteTokenIntegration(i.name).then((res) => {
          if (res) {
            Message.success('Integration deleted');
            load();
          }
        }),
      locale: locale().Dialog,
    });

  const rules = current?.rules || [];
  const saveRules = (next: TokenRule[]) => current && save({ ...current, rules: next });
  const move = (from: number, to: number) => {
    const next = [...rules];
    const [r] = next.splice(from, 1);
    next.splice(to, 0, r);
    saveRules(next);
  };

  const aliasOf = (name?: string) => {
    const i = items.find((x) => x.name === name);
    return (i && i.alias) || name;
  };

  const runTest = () => testToken(token.trim()).then((res) => res && setResult(res));

  return (
    <div className="token-integrations">
      <ListTitle
        title="Integrations"
        subTitle="Providers whose tokens machines sign in with, so VelaUX keeps no secret for them. Each rule says which tokens act as which service account, and what they may do."
        extButtons={[
          <Permission request={{ resource: 'tokenIntegration:*', action: 'create' }} project={''}>
            <Button
              type="primary"
              onClick={() =>
                setEditing({
                  isNew: true,
                  value: { name: '', type: 'github', issuer: kinds.github.issuer, audience: kinds.github.audience },
                })
              }
            >
              <Translation>New Integration</Translation>
            </Button>
          </Permission>,
        ]}
      />

      <section className="ti-access">
        <h3>How machines sign in here</h3>
        <Checkbox
          id="ti-personal-keys-allowed"
          checked={!access.personalKeysOff}
          onChange={(v: boolean) => saveAccess({ ...access, personalKeysOff: !v })}
        >
          Allow personal access keys
        </Checkbox>
        <div className="ti-muted">Off refuses every key a person makes to act as themselves, made or used.</div>
        <Checkbox
          id="ti-service-keys-allowed"
          checked={!access.serviceKeysOff}
          onChange={(v: boolean) => saveAccess({ ...access, serviceKeysOff: !v })}
        >
          Allow service access keys
        </Checkbox>
        <div className="ti-muted">
          Off refuses every key for a service account, made or used, so machines sign in only through integrations.
          Either way keys are kept, so switching back restores them, and portal access keys are never affected.
        </div>
        <Checkbox id="ti-globs" checked={access.globs} onChange={(v: boolean) => saveAccess({ ...access, globs: v })}>
          Allow glob patterns in rules
        </Checkbox>
        <div className="ti-muted">
          Off, rules match a claim exactly or by how it starts, and any glob rule stops matching.
        </div>
        <div className="ti-readonly">
          <label htmlFor="ti-readonly-users">Read-only keys for</label>
          <Select
            id="ti-readonly-users"
            mode="tag"
            hasClear
            placeholder="Users"
            locale={locale().Select}
            value={access.readOnlyUsers || []}
            dataSource={people.map((u) => ({ value: u.name, label: u.alias ? `${u.alias} (${u.name})` : u.name }))}
            onChange={(v: string[]) => saveAccess({ ...access, readOnlyUsers: v })}
          />
          <Select
            aria-label="Read-only keys for groups"
            mode="tag"
            hasClear
            placeholder="Groups"
            locale={locale().Select}
            value={access.readOnlyGroups || []}
            onChange={(v: string[]) => saveAccess({ ...access, readOnlyGroups: v })}
          />
        </div>
        <div className="ti-muted">
          Personal and service keys made by these users, or by anyone in these groups, may only list and read, however
          much their permission sets allow. Their keys already made are held to it too.
        </div>
      </section>

      <Table locale={locale().Table} dataSource={items} loading={loading} primaryKey="name" className="ti-table">
        <Table.Column
          title={<Translation>Name</Translation>}
          dataIndex="name"
          cell={(v: string, i: number, r: TokenIntegration) => (
            <div>
              <a className={r.name === selected ? 'ti-name on' : 'ti-name'} onClick={() => setSelected(r.name)}>
                {r.alias || v}
              </a>
              {r.installed && (
                <div className="ti-muted">
                  <Translation>Set by the install</Translation>
                </div>
              )}
            </div>
          )}
        />
        <Table.Column
          title={<Translation>Type</Translation>}
          dataIndex="type"
          cell={(v: string) => <span className="ti-kind">{kinds[v]?.label || v}</span>}
        />
        <Table.Column
          title={<Translation>Issuer and audience</Translation>}
          dataIndex="issuer"
          cell={(v: string, i: number, r: TokenIntegration) => (
            <div>
              <code>{v}</code>
              <div className="ti-muted">{r.audience}</div>
            </div>
          )}
        />
        <Table.Column
          title={<Translation>Rules</Translation>}
          dataIndex="rules"
          cell={(v?: TokenRule[]) => (v || []).length}
        />
        <Table.Column
          title={<Translation>Last token</Translation>}
          dataIndex="lastUsedAt"
          cell={(v: string, i: number, r: TokenIntegration) =>
            timeOf(v) ? (
              <div>
                {momentDate(v)}
                <div className="ti-muted">{r.lastUsedBy}</div>
              </div>
            ) : (
              <span className="ti-muted">Never</span>
            )
          }
        />
        <Table.Column
          title={<Translation>Status</Translation>}
          dataIndex="disabled"
          cell={(v?: boolean) => <StatusBadge tone={v ? 'neutral' : 'healthy'} label={v ? 'Disabled' : 'Enabled'} />}
        />
        <Table.Column
          title={<Translation>Actions</Translation>}
          dataIndex="name"
          cell={(v: string, i: number, r: TokenIntegration) =>
            r.installed ? (
              <span className="ti-muted" title="Change it in the install's tokenIntegrations">
                <Translation>Changed only by the install</Translation>
              </span>
            ) : (
              <Permission request={{ resource: `tokenIntegration:${r.name}`, action: 'update' }} project={''}>
                <RowAction
                  icon={<AiOutlineEdit />}
                  label="Edit"
                  onClick={() => setEditing({ isNew: false, value: r })}
                />
                <RowAction
                  icon={<AiOutlineStop />}
                  label={r.disabled ? 'Enable' : 'Disable'}
                  danger={!r.disabled}
                  onClick={() => save({ ...r, disabled: !r.disabled })}
                />
                <RowAction icon={<AiOutlineDelete />} label="Delete" danger onClick={() => remove(r)} />
              </Permission>
            )
          }
        />
      </Table>

      {current && (
        <section className="ti-detail">
          <div className="ti-detail-head">
            <h3>{current.alias || current.name}</h3>
            <span className="ti-muted">
              <code>{current.issuer}</code> audience {current.audience}
            </span>
            {current.installed ? (
              <span className="ti-muted">
                <Translation>{"Set by the install: change it in the install's tokenIntegrations."}</Translation>
              </span>
            ) : (
              <Permission request={{ resource: `tokenIntegration:${current.name}`, action: 'update' }} project={''}>
                <Button type="primary" onClick={() => setRule({ index: -1, rule: blankRule(current.type) })}>
                  <Translation>New Rule</Translation>
                </Button>
              </Permission>
            )}
          </div>
          <div className="ti-cols">
            <div className="ti-rules">
              <Table locale={locale().Table} dataSource={rules} primaryKey="id">
                <Table.Column title="#" cell={(v: unknown, i: number) => i + 1} width={44} />
                <Table.Column
                  title={<Translation>When the token has</Translation>}
                  cell={(v: unknown, i: number, r: TokenRule) => ruleClaims(r)}
                />
                <Table.Column title={<Translation>Acts as</Translation>} dataIndex="account" />
                <Table.Column
                  title={<Translation>May do</Translation>}
                  cell={(v: unknown, i: number, r: TokenRule) => (
                    <div>
                      {heldToText(sets, r.permissions || [], r.rules || [])}
                      {portal && (
                        <div className="ti-muted">
                          {r.hubLabels && r.hubLabels.length ? `Hubs labelled ${r.hubLabels.join(', ')}` : 'Every hub'}
                        </div>
                      )}
                    </div>
                  )}
                />
                <Table.Column
                  title={<Translation>Actions</Translation>}
                  cell={(v: unknown, i: number, r: TokenRule) =>
                    current.installed ? null : (
                      <Permission
                        request={{ resource: `tokenIntegration:${current.name}`, action: 'update' }}
                        project={''}
                      >
                        {i > 0 && (
                          <RowAction icon={<AiOutlineArrowUp />} label="Move up" onClick={() => move(i, i - 1)} />
                        )}
                        {i < rules.length - 1 && (
                          <RowAction icon={<AiOutlineArrowDown />} label="Move down" onClick={() => move(i, i + 1)} />
                        )}
                        <RowAction
                          icon={<AiOutlineEdit />}
                          label="Edit"
                          onClick={() => setRule({ index: i, rule: r })}
                        />
                        <RowAction
                          icon={<AiOutlineDelete />}
                          label="Delete"
                          danger
                          onClick={() => saveRules(rules.filter((_, j) => j !== i))}
                        />
                      </Permission>
                    )
                  }
                />
              </Table>
              <div className="ti-muted ti-note">
                Rules are checked top to bottom and the first whose claims all match wins. A token no rule matches is
                refused.
              </div>
            </div>
            <div className="ti-test">
              <h3>Test a token</h3>
              <Input.TextArea
                id="ti-test-token"
                rows={4}
                placeholder="Paste a token to see which rule it would match. Nothing is signed in."
                value={token}
                onChange={(v: string) => setToken(v)}
              />
              <Button onClick={runTest} disabled={!token.trim()}>
                <Translation>Test</Translation>
              </Button>
              {result && (
                <div className={!result.problem ? 'ti-result ok' : 'ti-result bad'}>
                  {!result.problem ? (
                    <b>
                      Matches rule {result.rule} of {aliasOf(result.integration)}. Acts as {result.account}, held to{' '}
                      {heldToText(sets, result.permissions || [], result.rules || [])}
                      {result.hubLabels && result.hubLabels.length
                        ? ` on hubs labelled ${result.hubLabels.join(', ')}`
                        : ''}
                      .
                    </b>
                  ) : (
                    <b>
                      {result.rule ? `Matches rule ${result.rule}, but it would be refused. ` : 'Would be refused. '}
                      {result.problem}
                    </b>
                  )}
                  {result.claims && (
                    <div className="ti-claims">
                      {[
                        'iss',
                        'sub',
                        'aud',
                        ...(kinds[items.find((i) => i.name === result.integration)?.type || 'oidc']?.claims || []),
                      ]
                        .filter((k, i, all) => all.indexOf(k) === i && result.claims && result.claims[k] !== undefined)
                        .map((k) => (
                          <div key={k}>
                            <code>{k}</code> {JSON.stringify(result.claims?.[k])}
                          </div>
                        ))}
                    </div>
                  )}
                </div>
              )}
            </div>
          </div>
        </section>
      )}

      {editing && (
        <IntegrationDialog
          isNew={editing.isNew}
          value={editing.value}
          onClose={() => setEditing(undefined)}
          onSave={(v) => save(v, editing.isNew).then((ok) => ok && setEditing(undefined))}
        />
      )}
      {rule && current && (
        <RuleDialog
          integration={current}
          draft={rule.rule}
          accounts={accounts}
          sets={sets}
          actions={actions}
          projects={projects}
          portal={portal}
          globs={access.globs}
          onClose={() => setRule(undefined)}
          onSave={(r) => {
            const next = [...rules];
            if (rule.index < 0) {
              next.push(r);
            } else {
              next[rule.index] = r;
            }
            saveRules(next)?.then((ok) => ok && setRule(undefined));
          }}
        />
      )}
    </div>
  );
};

const IntegrationDialog = (props: {
  isNew: boolean;
  value: TokenIntegration;
  onClose: () => void;
  onSave: (v: TokenIntegration) => void;
}) => {
  const [v, setV] = useState<TokenIntegration>(props.value);
  const kind = kinds[v.type] || kinds.oidc;
  const pick = (type: string) =>
    setV((old) => ({
      ...old,
      type,
      issuer:
        !old.issuer || Object.values(kinds).some((k) => k.issuer === old.issuer) ? kinds[type].issuer : old.issuer,
      audience:
        !old.audience || Object.values(kinds).some((k) => k.audience === old.audience)
          ? kinds[type].audience
          : old.audience,
    }));
  return (
    <Dialog
      visible
      title={props.isNew ? 'New Integration' : `Edit ${v.alias || v.name}`}
      style={{ width: 600 }}
      onOk={() => props.onSave(v)}
      onCancel={props.onClose}
      onClose={props.onClose}
      locale={locale().Dialog}
    >
      <div className="ti-form">
        <label>Type</label>
        <Radio.Group
          value={v.type}
          onChange={(t: string | number | boolean) => pick(String(t))}
          dataSource={Object.keys(kinds).map((k) => ({ value: k, label: kinds[k].label }))}
        />
        <div className="ti-muted">{kind.help}</div>
        <div className="ti-row">
          <div>
            <label>Name</label>
            <Input
              id="ti-name"
              value={v.name}
              disabled={!props.isNew}
              placeholder="github-actions"
              onChange={(name: string) => setV({ ...v, name })}
            />
          </div>
          <div>
            <label>Alias</label>
            <Input
              id="ti-alias"
              value={v.alias}
              placeholder="GitHub Actions"
              onChange={(alias: string) => setV({ ...v, alias })}
            />
          </div>
        </div>
        <label>Issuer</label>
        <Input
          id="ti-issuer"
          value={v.issuer}
          placeholder={kind.issuer}
          onChange={(issuer: string) => setV({ ...v, issuer })}
        />
        <div className="ti-muted">
          The tokens&apos; iss, exactly. It must be https, or plain http only on this machine.
        </div>
        <label>Audience</label>
        <Input
          id="ti-audience"
          value={v.audience}
          placeholder={kind.audience}
          onChange={(audience: string) => setV({ ...v, audience })}
        />
        <div className="ti-muted">
          What a token&apos;s aud must hold, so a token minted for something else is never taken.
        </div>
        <label>JWKS URL (optional)</label>
        <Input
          id="ti-jwks"
          value={v.jwksURL}
          placeholder="https://127.0.0.1:6443/openid/v1/jwks"
          onChange={(jwksURL: string) => setV({ ...v, jwksURL })}
        />
        <div className="ti-muted">
          Where the signing keys are, when VelaUX cannot find them by discovery at the issuer.
        </div>
        <label>CA bundle (optional)</label>
        <Input.TextArea
          id="ti-ca"
          rows={3}
          value={v.caBundle}
          placeholder="-----BEGIN CERTIFICATE-----"
          onChange={(caBundle: string) => setV({ ...v, caBundle })}
        />
      </div>
    </Dialog>
  );
};

const RuleDialog = (props: {
  integration: TokenIntegration;
  draft: TokenRule;
  accounts: User[];
  sets: PermissionSet[];
  actions: PermissionAction[];
  projects: string[];
  portal: boolean;
  globs: boolean;
  onClose: () => void;
  onSave: (r: TokenRule) => void;
}) => {
  const [r, setR] = useState<TokenRule>(props.draft);
  const [labels, setLabels] = useState((props.draft.hubLabels || []).join(', '));
  const [ownRules, setOwnRules] = useState((props.draft.rules || []).map(toDraft));
  const kind = kinds[props.integration.type] || kinds.oidc;
  const setClaim = (i: number, c: Partial<ClaimMatch>) =>
    setR({ ...r, claims: r.claims.map((old, j) => (j === i ? { ...old, ...c } : old)) });
  const ops = Object.keys(opLabels).filter((o) => o !== 'glob' || props.globs || r.claims.some((c) => c.op === 'glob'));
  return (
    <Dialog
      visible
      title={`${props.draft.account ? 'Edit rule' : 'New rule'} for ${
        props.integration.alias || props.integration.name
      }`}
      style={{ width: 800 }}
      onOk={() =>
        props.onSave({
          ...r,
          rules: fromDrafts(ownRules),
          hubLabels: labels
            .split(/[\s,]+/)
            .map((l) => l.trim())
            .filter(Boolean),
        })
      }
      onCancel={props.onClose}
      onClose={props.onClose}
      locale={locale().Dialog}
    >
      <div className="ti-form">
        <label>When the token has all of</label>
        {r.claims.map((c, i) => (
          <div className="ti-cond" key={i}>
            <Select.AutoComplete
              id={`ti-claim-${i}`}
              value={c.claim}
              dataSource={kind.claims}
              onChange={(claim: string) => setClaim(i, { claim })}
            />
            <Select
              id={`ti-op-${i}`}
              value={c.op}
              dataSource={ops.map((o) => ({ value: o, label: opLabels[o] }))}
              onChange={(op: string) => setClaim(i, { op })}
            />
            <Input
              id={`ti-value-${i}`}
              value={c.value}
              placeholder="acme/shop"
              onChange={(value: string) => setClaim(i, { value })}
            />
            <Button
              text
              disabled={r.claims.length < 2}
              onClick={() => setR({ ...r, claims: r.claims.filter((_, j) => j !== i) })}
            >
              ×
            </Button>
          </div>
        ))}
        <div>
          <Button
            text
            type="primary"
            onClick={() => setR({ ...r, claims: [...r.claims, { claim: '', op: 'equals', value: '' }] })}
          >
            + Add a claim
          </Button>
          <span className="ti-muted">
            {' '}
            Suggested for {kind.label}: {kind.claims.join(', ')}.
          </span>
        </div>
        {!props.globs && (
          <div className="ti-muted">
            Glob patterns are switched off here, so claims match exactly or by how they start.
          </div>
        )}

        <label>Acts as service account</label>
        <Select
          id="ti-account"
          value={r.account || undefined}
          placeholder="Choose a service account"
          locale={locale().Select}
          dataSource={props.accounts.map((u) => ({
            value: u.name,
            label: u.alias ? `${u.alias} (${u.name})` : u.name,
          }))}
          onChange={(account: string) => setR({ ...r, account })}
        />
        <div className="ti-muted">
          {props.accounts.length
            ? props.portal
              ? "Its roles here decide what it may do on this Global Portal, and each hub's admin grants it project roles there."
              : 'Its roles here decide what it may do.'
            : 'No service accounts yet. Make one on the Users page, as a new user of the service account kind.'}
        </div>

        <label>Permission sets</label>
        <Select
          locale={locale().Select}
          mode="multiple"
          showSearch
          placeholder="Choose permission sets"
          value={r.permissions}
          dataSource={keySetChoices(props.sets, props.portal)}
          onChange={(permissions: string[]) => setR({ ...r, permissions })}
        />
        <div className="ti-muted">
          A job does what the account may and one of these sets, or its own permissions, allow, no more. A custom set
          must exist on each VelaUX the job reaches.
        </div>

        <label>More permissions</label>
        <RulesField
          rules={ownRules}
          known={props.actions}
          projects={props.projects}
          everyProject="Every project"
          onChange={setOwnRules}
        />
        {props.portal && (
          <>
            <label>Only hubs labelled</label>
            <Input id="ti-labels" value={labels} placeholder="env=prod" onChange={(v: string) => setLabels(v)} />
            <div className="ti-muted">The token reaches only hubs carrying all of these. Empty is every hub.</div>
          </>
        )}
      </div>
    </Dialog>
  );
};

export default TokenIntegrations;
