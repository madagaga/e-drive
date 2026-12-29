import '../backup/backup_remote.dart';
import 'share_models.dart';

/// Where a new share goes: the last choice of the user while it still works, else the receiving folder when the
/// instance has it, else the default space of the backup, else null (ask).
///
/// [inbox] and [spaces] are null when the instance could not be asked: the remembered and configured choices are then
/// trusted, and the upload says later if they no longer work.
ShareDestination? chooseDestination({
  ShareDestination? remembered,
  bool? inbox,
  List<RemoteSpace>? spaces,
  String? defaultSpaceId,
  String? defaultSpaceName,
}) {
  bool writable(String id) =>
      spaces == null || spaces.any((s) => s.id == id && s.writable);

  if (remembered != null) {
    if (remembered.isInbox ? inbox != false : writable(remembered.spaceId!)) {
      return remembered;
    }
  }
  if (inbox == true) return const ShareDestination.inbox();
  if (defaultSpaceId != null && writable(defaultSpaceId)) {
    return ShareDestination.folder(defaultSpaceId, defaultSpaceName);
  }
  return null;
}
