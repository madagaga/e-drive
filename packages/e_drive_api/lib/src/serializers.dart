//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_import

import 'package:one_of_serializer/any_of_serializer.dart';
import 'package:one_of_serializer/one_of_serializer.dart';
import 'package:built_collection/built_collection.dart';
import 'package:built_value/json_object.dart';
import 'package:built_value/serializer.dart';
import 'package:built_value/standard_json_plugin.dart';
import 'package:built_value/iso_8601_date_time_serializer.dart';
import 'package:e_drive_api/src/date_serializer.dart';
import 'package:e_drive_api/src/model/date.dart';

import 'package:e_drive_api/src/model/album.dart';
import 'package:e_drive_api/src/model/album_view.dart';
import 'package:e_drive_api/src/model/android_app.dart';
import 'package:e_drive_api/src/model/auth_state.dart';
import 'package:e_drive_api/src/model/browse_item.dart';
import 'package:e_drive_api/src/model/browse_page.dart';
import 'package:e_drive_api/src/model/claim_device_pairing200_response.dart';
import 'package:e_drive_api/src/model/claim_device_pairing_request.dart';
import 'package:e_drive_api/src/model/error.dart';
import 'package:e_drive_api/src/model/file_kind.dart';
import 'package:e_drive_api/src/model/inline_object1.dart';
import 'package:e_drive_api/src/model/kind_stats.dart';
import 'package:e_drive_api/src/model/kind_total.dart';
import 'package:e_drive_api/src/model/list_albums200_response.dart';
import 'package:e_drive_api/src/model/list_links200_response.dart';
import 'package:e_drive_api/src/model/list_nodes200_response.dart';
import 'package:e_drive_api/src/model/list_spaces200_response.dart';
import 'package:e_drive_api/src/model/media.dart';
import 'package:e_drive_api/src/model/media_detail.dart';
import 'package:e_drive_api/src/model/media_detail_all_of_albums.dart';
import 'package:e_drive_api/src/model/node.dart';
import 'package:e_drive_api/src/model/photo.dart';
import 'package:e_drive_api/src/model/photos_page.dart';
import 'package:e_drive_api/src/model/photos_summary.dart';
import 'package:e_drive_api/src/model/photos_summary_months_inner.dart';
import 'package:e_drive_api/src/model/poll_device_pairing200_response.dart';
import 'package:e_drive_api/src/model/poll_device_pairing_request.dart';
import 'package:e_drive_api/src/model/receiving_folder.dart';
import 'package:e_drive_api/src/model/receiving_folder_proposed.dart';
import 'package:e_drive_api/src/model/recent_files.dart';
import 'package:e_drive_api/src/model/recent_group.dart';
import 'package:e_drive_api/src/model/search_hit.dart';
import 'package:e_drive_api/src/model/search_result.dart';
import 'package:e_drive_api/src/model/share_link.dart';
import 'package:e_drive_api/src/model/skipped_space.dart';
import 'package:e_drive_api/src/model/space.dart';
import 'package:e_drive_api/src/model/space_capacity.dart';
import 'package:e_drive_api/src/model/version.dart';

part 'serializers.g.dart';

@SerializersFor([
  Album,
  AlbumView,
  AndroidApp,
  AuthState,
  BrowseItem,
  BrowsePage,
  ClaimDevicePairing200Response,
  ClaimDevicePairingRequest,
  Error,
  FileKind,
  InlineObject1,
  KindStats,
  KindTotal,
  ListAlbums200Response,
  ListLinks200Response,
  ListNodes200Response,
  ListSpaces200Response,
  Media,$Media,
  MediaDetail,
  MediaDetailAllOfAlbums,
  Node,
  Photo,
  PhotosPage,
  PhotosSummary,
  PhotosSummaryMonthsInner,
  PollDevicePairing200Response,
  PollDevicePairingRequest,
  ReceivingFolder,
  ReceivingFolderProposed,
  RecentFiles,
  RecentGroup,
  SearchHit,
  SearchResult,
  ShareLink,
  SkippedSpace,
  Space,
  SpaceCapacity,
  Version,
])
Serializers serializers = (_$serializers.toBuilder()
      ..add(Media.serializer)
      ..add(const OneOfSerializer())
      ..add(const AnyOfSerializer())
      ..add(const DateSerializer())
      ..add(Iso8601DateTimeSerializer()))
    .build();

Serializers standardSerializers =
    (serializers.toBuilder()..addPlugin(StandardJsonPlugin())).build();
