/// A `major.minor.patch` version. A leading `v`, and a pre-release or build suffix, are ignored.
class AppVersion implements Comparable<AppVersion> {
  const AppVersion(this.major, this.minor, this.patch);

  final int major;
  final int minor;
  final int patch;

  static final _pattern = RegExp(
    r'^v?(\d+)(?:\.(\d+))?(?:\.(\d+))?(?:[-+].*)?$',
  );

  static AppVersion? tryParse(String? text) {
    final m = text == null ? null : _pattern.firstMatch(text.trim());
    if (m == null) return null;
    int part(int i) => int.tryParse(m.group(i) ?? '0') ?? 0;
    return AppVersion(part(1), part(2), part(3));
  }

  @override
  int compareTo(AppVersion other) => major != other.major
      ? major.compareTo(other.major)
      : minor != other.minor
      ? minor.compareTo(other.minor)
      : patch.compareTo(other.patch);

  bool operator <(AppVersion other) => compareTo(other) < 0;
  bool operator >(AppVersion other) => compareTo(other) > 0;
}
