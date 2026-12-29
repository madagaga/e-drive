//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:e_drive_api/src/model/media_detail_all_of_albums.dart';
import 'package:e_drive_api/src/model/media.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'media_detail.g.dart';

/// Details of an image or a video (`getMediaInfo`): the `Media` fields plus what the listings leave out.
///
/// Properties:
/// * [kind] 
/// * [mime] - Judged from the file extension.
/// * [takenAt] - Capture time: the EXIF or QuickTime date when there is one, else the modification time of the file. `null` until the file has been processed in the background. 
/// * [takenSource] - Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
/// * [width] - Displayed width in pixels (orientation and rotation applied); `null` when unknown.
/// * [height] - Displayed height in pixels (orientation and rotation applied); `null` when unknown.
/// * [durationMs] - Duration of a video in milliseconds; `null` for images or when unknown.
/// * [hasThumb] - Whether the grid thumbnail is ready (`thumb_status` is `done`).
/// * [thumbStatus] - `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
/// * [thumbKey] - Identifies the content of the thumbnail (null until it is ready), the rotation included. Pass it as `v` to `getThumbnail` to make the URL immutable. 
/// * [rotation] - The user's rotation in degrees clockwise (see `setRotation`).
/// * [liveVideo] - Live Photo: the node id (same space) of the short video that goes with this still, paired by base name in the same folder (`IMG_0001.HEIC` + `IMG_0001.MOV`, captured within 3 s when both times come from the metadata, no ambiguity). Play it with `downloadFile`. `null` for anything else. The paired video is left out of `listPhotos` (it stays a normal file in the folder listing). 
/// * [codec] - Video codec as a four-character code from the MP4 sample description (`avc1`, `hvc1`, `hev1`, `av01`, `vp09`...); `null` when unknown or for images. Lets a client ask `video.canPlayType` before loading the file. (There is no server-side transcoding.) 
/// * [thumbFromPreview] - True when the thumbnail was made from a JPEG preview embedded in the file (raw formats, some HEIC) instead of a full decode: a candidate for a later \"regenerate in full quality\". 
/// * [id] 
/// * [spaceId] 
/// * [spaceName] 
/// * [name] 
/// * [path] 
/// * [folderPath] - Path of the folder that contains the file (`/` for the root of the space).
/// * [size] 
/// * [mtime] 
/// * [cameraMake] 
/// * [cameraModel] 
/// * [favorite] 
/// * [albums] - The virtual albums that contain the file.
@BuiltValue()
abstract class MediaDetail implements Media, Built<MediaDetail, MediaDetailBuilder> {
  @BuiltValueField(wireName: r'space_name')
  String get spaceName;

  /// Path of the folder that contains the file (`/` for the root of the space).
  @BuiltValueField(wireName: r'folder_path')
  String get folderPath;

  @BuiltValueField(wireName: r'space_id')
  String get spaceId;

  @BuiltValueField(wireName: r'path')
  String get path;

  /// The virtual albums that contain the file.
  @BuiltValueField(wireName: r'albums')
  BuiltList<MediaDetailAllOfAlbums> get albums;

  @BuiltValueField(wireName: r'size')
  int get size;

  @BuiltValueField(wireName: r'name')
  String get name;

  @BuiltValueField(wireName: r'camera_model')
  String? get cameraModel;

  @BuiltValueField(wireName: r'id')
  String get id;

  @BuiltValueField(wireName: r'mtime')
  DateTime get mtime;

  @BuiltValueField(wireName: r'camera_make')
  String? get cameraMake;

  @BuiltValueField(wireName: r'favorite')
  bool get favorite;

  MediaDetail._();

  factory MediaDetail([void updates(MediaDetailBuilder b)]) = _$MediaDetail;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(MediaDetailBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<MediaDetail> get serializer => _$MediaDetailSerializer();
}

class _$MediaDetailSerializer implements PrimitiveSerializer<MediaDetail> {
  @override
  final Iterable<Type> types = const [MediaDetail, _$MediaDetail];

  @override
  final String wireName = r'MediaDetail';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    MediaDetail object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'albums';
    yield serializers.serialize(
      object.albums,
      specifiedType: const FullType(BuiltList, [FullType(MediaDetailAllOfAlbums)]),
    );
    yield r'mime';
    yield serializers.serialize(
      object.mime,
      specifiedType: const FullType(String),
    );
    yield r'taken_source';
    yield object.takenSource == null ? null : serializers.serialize(
      object.takenSource,
      specifiedType: const FullType.nullable(MediaTakenSourceEnum),
    );
    yield r'mtime';
    yield serializers.serialize(
      object.mtime,
      specifiedType: const FullType(DateTime),
    );
    yield r'thumb_key';
    yield object.thumbKey == null ? null : serializers.serialize(
      object.thumbKey,
      specifiedType: const FullType.nullable(String),
    );
    if (object.liveVideo != null) {
      yield r'live_video';
      yield serializers.serialize(
        object.liveVideo,
        specifiedType: const FullType.nullable(String),
      );
    }
    yield r'space_name';
    yield serializers.serialize(
      object.spaceName,
      specifiedType: const FullType(String),
    );
    yield r'folder_path';
    yield serializers.serialize(
      object.folderPath,
      specifiedType: const FullType(String),
    );
    yield r'space_id';
    yield serializers.serialize(
      object.spaceId,
      specifiedType: const FullType(String),
    );
    yield r'path';
    yield serializers.serialize(
      object.path,
      specifiedType: const FullType(String),
    );
    yield r'has_thumb';
    yield serializers.serialize(
      object.hasThumb,
      specifiedType: const FullType(bool),
    );
    yield r'id';
    yield serializers.serialize(
      object.id,
      specifiedType: const FullType(String),
    );
    yield r'thumb_status';
    yield serializers.serialize(
      object.thumbStatus,
      specifiedType: const FullType(MediaThumbStatusEnum),
    );
    yield r'height';
    yield object.height == null ? null : serializers.serialize(
      object.height,
      specifiedType: const FullType.nullable(int),
    );
    yield r'kind';
    yield serializers.serialize(
      object.kind,
      specifiedType: const FullType(MediaKindEnum),
    );
    if (object.thumbFromPreview != null) {
      yield r'thumb_from_preview';
      yield serializers.serialize(
        object.thumbFromPreview,
        specifiedType: const FullType(bool),
      );
    }
    yield r'rotation';
    yield serializers.serialize(
      object.rotation,
      specifiedType: const FullType(MediaRotationEnum),
    );
    if (object.codec != null) {
      yield r'codec';
      yield serializers.serialize(
        object.codec,
        specifiedType: const FullType.nullable(String),
      );
    }
    yield r'size';
    yield serializers.serialize(
      object.size,
      specifiedType: const FullType(int),
    );
    yield r'taken_at';
    yield object.takenAt == null ? null : serializers.serialize(
      object.takenAt,
      specifiedType: const FullType.nullable(DateTime),
    );
    yield r'name';
    yield serializers.serialize(
      object.name,
      specifiedType: const FullType(String),
    );
    yield r'camera_model';
    yield object.cameraModel == null ? null : serializers.serialize(
      object.cameraModel,
      specifiedType: const FullType.nullable(String),
    );
    yield r'width';
    yield object.width == null ? null : serializers.serialize(
      object.width,
      specifiedType: const FullType.nullable(int),
    );
    yield r'camera_make';
    yield object.cameraMake == null ? null : serializers.serialize(
      object.cameraMake,
      specifiedType: const FullType.nullable(String),
    );
    yield r'favorite';
    yield serializers.serialize(
      object.favorite,
      specifiedType: const FullType(bool),
    );
    yield r'duration_ms';
    yield object.durationMs == null ? null : serializers.serialize(
      object.durationMs,
      specifiedType: const FullType.nullable(int),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    MediaDetail object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required MediaDetailBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'albums':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(BuiltList, [FullType(MediaDetailAllOfAlbums)]),
          ) as BuiltList<MediaDetailAllOfAlbums>;
          result.albums.replace(valueDes);
          break;
        case r'mime':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.mime = valueDes;
          break;
        case r'taken_source':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(MediaTakenSourceEnum),
          ) as MediaTakenSourceEnum?;
          if (valueDes == null) continue;
          result.takenSource = valueDes;
          break;
        case r'mtime':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(DateTime),
          ) as DateTime;
          result.mtime = valueDes;
          break;
        case r'thumb_key':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.thumbKey = valueDes;
          break;
        case r'live_video':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.liveVideo = valueDes;
          break;
        case r'space_name':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.spaceName = valueDes;
          break;
        case r'folder_path':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.folderPath = valueDes;
          break;
        case r'space_id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.spaceId = valueDes;
          break;
        case r'path':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.path = valueDes;
          break;
        case r'has_thumb':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.hasThumb = valueDes;
          break;
        case r'id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.id = valueDes;
          break;
        case r'thumb_status':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(MediaThumbStatusEnum),
          ) as MediaThumbStatusEnum;
          result.thumbStatus = valueDes;
          break;
        case r'height':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(int),
          ) as int?;
          if (valueDes == null) continue;
          result.height = valueDes;
          break;
        case r'kind':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(MediaKindEnum),
          ) as MediaKindEnum;
          result.kind = valueDes;
          break;
        case r'thumb_from_preview':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.thumbFromPreview = valueDes;
          break;
        case r'rotation':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(MediaRotationEnum),
          ) as MediaRotationEnum;
          result.rotation = valueDes;
          break;
        case r'codec':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.codec = valueDes;
          break;
        case r'size':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(int),
          ) as int;
          result.size = valueDes;
          break;
        case r'taken_at':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(DateTime),
          ) as DateTime?;
          if (valueDes == null) continue;
          result.takenAt = valueDes;
          break;
        case r'name':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.name = valueDes;
          break;
        case r'camera_model':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.cameraModel = valueDes;
          break;
        case r'width':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(int),
          ) as int?;
          if (valueDes == null) continue;
          result.width = valueDes;
          break;
        case r'camera_make':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.cameraMake = valueDes;
          break;
        case r'favorite':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.favorite = valueDes;
          break;
        case r'duration_ms':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(int),
          ) as int?;
          if (valueDes == null) continue;
          result.durationMs = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  MediaDetail deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = MediaDetailBuilder();
    final serializedList = (serialized as Iterable<Object?>).toList();
    final unhandled = <Object?>[];
    _deserializeProperties(
      serializers,
      serialized,
      specifiedType: specifiedType,
      serializedList: serializedList,
      unhandled: unhandled,
      result: result,
    );
    return result.build();
  }
}

class MediaDetailKindEnum extends EnumClass {

  @BuiltValueEnumConst(wireName: r'image')
  static const MediaDetailKindEnum image = _$mediaDetailKindEnum_image;
  @BuiltValueEnumConst(wireName: r'video')
  static const MediaDetailKindEnum video = _$mediaDetailKindEnum_video;

  static Serializer<MediaDetailKindEnum> get serializer => _$mediaDetailKindEnumSerializer;

  const MediaDetailKindEnum._(String name): super(name);

  static BuiltSet<MediaDetailKindEnum> get values => _$mediaDetailKindEnumValues;
  static MediaDetailKindEnum valueOf(String name) => _$mediaDetailKindEnumValueOf(name);
}

class MediaDetailTakenSourceEnum extends EnumClass {

  /// Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
  @BuiltValueEnumConst(wireName: r'exif')
  static const MediaDetailTakenSourceEnum exif = _$mediaDetailTakenSourceEnum_exif;
  /// Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
  @BuiltValueEnumConst(wireName: r'sidecar')
  static const MediaDetailTakenSourceEnum sidecar = _$mediaDetailTakenSourceEnum_sidecar;
  /// Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
  @BuiltValueEnumConst(wireName: r'file')
  static const MediaDetailTakenSourceEnum file = _$mediaDetailTakenSourceEnum_file;
  /// Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
  @BuiltValueEnumConst(wireName: r'upload')
  static const MediaDetailTakenSourceEnum upload = _$mediaDetailTakenSourceEnum_upload;

  static Serializer<MediaDetailTakenSourceEnum> get serializer => _$mediaDetailTakenSourceEnumSerializer;

  const MediaDetailTakenSourceEnum._(String name): super(name);

  static BuiltSet<MediaDetailTakenSourceEnum> get values => _$mediaDetailTakenSourceEnumValues;
  static MediaDetailTakenSourceEnum valueOf(String name) => _$mediaDetailTakenSourceEnumValueOf(name);
}

class MediaDetailThumbStatusEnum extends EnumClass {

  /// `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
  @BuiltValueEnumConst(wireName: r'pending')
  static const MediaDetailThumbStatusEnum pending = _$mediaDetailThumbStatusEnum_pending;
  /// `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
  @BuiltValueEnumConst(wireName: r'done')
  static const MediaDetailThumbStatusEnum done = _$mediaDetailThumbStatusEnum_done;
  /// `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
  @BuiltValueEnumConst(wireName: r'failed')
  static const MediaDetailThumbStatusEnum failed = _$mediaDetailThumbStatusEnum_failed;
  /// `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
  @BuiltValueEnumConst(wireName: r'unsupported')
  static const MediaDetailThumbStatusEnum unsupported = _$mediaDetailThumbStatusEnum_unsupported;

  static Serializer<MediaDetailThumbStatusEnum> get serializer => _$mediaDetailThumbStatusEnumSerializer;

  const MediaDetailThumbStatusEnum._(String name): super(name);

  static BuiltSet<MediaDetailThumbStatusEnum> get values => _$mediaDetailThumbStatusEnumValues;
  static MediaDetailThumbStatusEnum valueOf(String name) => _$mediaDetailThumbStatusEnumValueOf(name);
}

class MediaDetailRotationEnum extends EnumClass {

  /// The user's rotation in degrees clockwise (see `setRotation`).
  @BuiltValueEnumConst(wireNumber: 0)
  static const MediaDetailRotationEnum number0 = _$mediaDetailRotationEnum_number0;
  /// The user's rotation in degrees clockwise (see `setRotation`).
  @BuiltValueEnumConst(wireNumber: 90)
  static const MediaDetailRotationEnum number90 = _$mediaDetailRotationEnum_number90;
  /// The user's rotation in degrees clockwise (see `setRotation`).
  @BuiltValueEnumConst(wireNumber: 180)
  static const MediaDetailRotationEnum number180 = _$mediaDetailRotationEnum_number180;
  /// The user's rotation in degrees clockwise (see `setRotation`).
  @BuiltValueEnumConst(wireNumber: 270)
  static const MediaDetailRotationEnum number270 = _$mediaDetailRotationEnum_number270;

  static Serializer<MediaDetailRotationEnum> get serializer => _$mediaDetailRotationEnumSerializer;

  const MediaDetailRotationEnum._(String name): super(name);

  static BuiltSet<MediaDetailRotationEnum> get values => _$mediaDetailRotationEnumValues;
  static MediaDetailRotationEnum valueOf(String name) => _$mediaDetailRotationEnumValueOf(name);
}

