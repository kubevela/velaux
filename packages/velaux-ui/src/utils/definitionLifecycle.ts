// DefinitionLifecycleMarks are the lifecycle fields the API reports on a definition.
export interface DefinitionLifecycleMarks {
  deprecated?: boolean;
  deprecatedPermitted?: boolean;
  deprecatedBy?: string;
  retired?: boolean;
}

// DefinitionLifecycle is the tag a definition's lifecycle shows and what
// admission does with a new use of it.
export interface DefinitionLifecycle {
  label: 'Retired' | 'Deprecated';
  newUse: 'refused-retired' | 'refused' | 'warned';
  // by is the <addon>@<version> whose upgrade left it out.
  by?: string;
}

// lifecycleOf reads a definition's lifecycle, undefined for one in use.
export function lifecycleOf(d: DefinitionLifecycleMarks): DefinitionLifecycle | undefined {
  if (d.retired) {
    return { label: 'Retired', newUse: 'refused-retired' };
  }
  if (!d.deprecated) {
    return undefined;
  }
  const l: DefinitionLifecycle = { label: 'Deprecated', newUse: d.deprecatedPermitted ? 'warned' : 'refused' };
  if (d.deprecatedBy) {
    l.by = d.deprecatedBy;
  }
  return l;
}
