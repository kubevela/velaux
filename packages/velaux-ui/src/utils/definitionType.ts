import { splitType } from './definitionVersion';
import { sha256Hex } from './sha256';

// A crate's definition is typed crate/line/name in an Application (KEP-2.20), but
// its object, which the definition routes take, is named crate-line-name.
const crateLine = /^v\d+(alpha\d+|beta\d+)?$/;

// maxObjectName is the Kubernetes object-name limit KubeVela keeps a crate's
// definition name within.
const maxObjectName = 253;

// truncateName is KubeVela's naming.TruncateName: past the limit, a name keeps
// its head and ends in 8 hex characters of the full name's SHA-256.
function truncateName(name: string): string {
  if (name.length <= maxObjectName) {
    return name;
  }
  const suffix = '-' + sha256Hex(name).slice(0, 8);
  const prefix = name.slice(0, maxObjectName - suffix.length).replace(/\.+$/, '');
  return prefix ? prefix + suffix : name.slice(0, maxObjectName);
}

// crateLineOf is the line a crate's type follows, or undefined for a type
// outside any crate.
export function crateLineOf(type?: string): string | undefined {
  const parts = splitType(type).name.split('/');
  return parts.length === 3 && parts.every((p) => p) && crateLine.test(parts[1]) ? parts[1] : undefined;
}

// definitionObject is the name of the definition object a type resolves to,
// without its pin.
export function definitionObject(type?: string): string {
  const { name } = splitType(type);
  const parts = name.split('/');
  if (parts.length === 3 && parts.every((p) => p) && crateLine.test(parts[1])) {
    return truncateName(parts.join('-'));
  }
  return name;
}

// typeKey is a type with no slash, as a URL path segment or permission resource
// holds it: its object's name, and its pin if any.
export function typeKey(type?: string): string {
  const { version } = splitType(type);
  const object = definitionObject(type);
  return version ? `${object}@${version}` : object;
}

// crateReference is a crate's type as an Application writes it, without its
// pin, which a redirect to the definition replacing it is found by; undefined
// for a type outside any crate.
export function crateReference(type?: string): string | undefined {
  return crateLineOf(type) ? splitType(type).name : undefined;
}

// typeShortName is a type's own name, without crate, line or pin, for a name a
// type gives by default.
export function typeShortName(type?: string): string {
  const { name } = splitType(type);
  return name.slice(name.lastIndexOf('/') + 1);
}

// compactType is a type as somewhere short of space shows it: a crate's type
// by its own name, any other by its name as written, neither with its pin.
export function compactType(type?: string): string {
  return crateLineOf(type) ? typeShortName(type) : splitType(type).name;
}
