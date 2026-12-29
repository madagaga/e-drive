//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'media.g.dart';

/// Media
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
@BuiltValue(instantiable: false)
abstract class Media  {
  @BuiltValueField(wireName: r'kind')
  MediaKindEnum get kind;
  // enum kindEnum {  image,  video,  };

  /// Judged from the file extension.
  @BuiltValueField(wireName: r'mime')
  String get mime;

  /// Capture time: the EXIF or QuickTime date when there is one, else the modification time of the file. `null` until the file has been processed in the background. 
  @BuiltValueField(wireName: r'taken_at')
  DateTime? get takenAt;

  /// Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
  @BuiltValueField(wireName: r'taken_source')
  MediaTakenSourceEnum? get takenSource;
  // enum takenSourceEnum {  exif,  sidecar,  file,  upload,  ,  };

  /// Displayed width in pixels (orientation and rotation applied); `null` when unknown.
  @BuiltValueField(wireName: r'width')
  int? get width;

  /// Displayed height in pixels (orientation and rotation applied); `null` when unknown.
  @BuiltValueField(wireName: r'height')
  int? get height;

  /// Duration of a video in milliseconds; `null` for images or when unknown.
  @BuiltValueField(wireName: r'duration_ms')
  int? get durationMs;

  /// Whether the grid thumbnail is ready (`thumb_status` is `done`).
  @BuiltValueField(wireName: r'has_thumb')
  bool get hasThumb;

  /// `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
  @BuiltValueField(wireName: r'thumb_status')
  MediaThumbStatusEnum get thumbStatus;
  // enum thumbStatusEnum {  pending,  done,  failed,  unsupported,  };

  /// Identifies the content of the thumbnail (null until it is ready), the rotation included. Pass it as `v` to `getThumbnail` to make the URL immutable. 
  @BuiltValueField(wireName: r'thumb_key')
  String? get thumbKey;

  /// The user's rotation in degrees clockwise (see `setRotation`).
  @BuiltValueField(wireName: r'rotation')
  MediaRotationEnum get rotation;
  // enum rotationEnum {  0,  90,  180,  270,  };

  /// Live Photo: the node id (same space) of the short video that goes with this still, paired by base name in the same folder (`IMG_0001.HEIC` + `IMG_0001.MOV`, captured within 3 s when both times come from the metadata, no ambiguity). Play it with `downloadFile`. `null` for anything else. The paired video is left out of `listPhotos` (it stays a normal file in the folder listing). 
  @BuiltValueField(wireName: r'live_video')
  String? get liveVideo;

  /// Video codec as a four-character code from the MP4 sample description (`avc1`, `hvc1`, `hev1`, `av01`, `vp09`...); `null` when unknown or for images. Lets a client ask `video.canPlayType` before loading the file. (There is no server-side transcoding.) 
  @BuiltValueField(wireName: r'codec')
  String? get codec;

  /// True when the thumbnail was made from a JPEG preview embedded in the file (raw formats, some HEIC) instead of a full decode: a candidate for a later \"regenerate in full quality\". 
  @BuiltValueField(wireName: r'thumb_from_preview')
  bool? get thumbFromPreview;

  @BuiltValueSerializer(custom: true)
  static Serializer<Media> get serializer => _$MediaSerializer();
}

class _$MediaSerializer implements PrimitiveSerializer<Media> {
  @override
  final Iterable<Type> types = const [Media];

  @override
  final String wireName = r'Media';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    Media object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'kind';
    yield serializers.serialize(
      object.kind,
      specifiedType: const FullType(MediaKindEnum),
    );
    yield r'mime';
    yield serializers.serialize(
      object.mime,
      specifiedType: const FullType(String),
    );
    yield r'taken_at';
    yield object.takenAt == null ? null : serializers.serialize(
      object.takenAt,
      specifiedType: const FullType.nullable(DateTime),
    );
    yield r'taken_source';
    yield object.takenSource == null ? null : serializers.serialize(
      object.takenSource,
      specifiedType: const FullType.nullable(MediaTakenSourceEnum),
    );
    yield r'width';
    yield object.width == null ? null : serializers.serialize(
      object.width,
      specifiedType: const FullType.nullable(int),
    );
    yield r'height';
    yield object.height == null ? null : serializers.serialize(
      object.height,
      specifiedType: const FullType.nullable(int),
    );
    yield r'duration_ms';
    yield object.durationMs == null ? null : serializers.serialize(
      object.durationMs,
      specifiedType: const FullType.nullable(int),
    );
    yield r'has_thumb';
    yield serializers.serialize(
      object.hasThumb,
      specifiedType: const FullType(bool),
    );
    yield r'thumb_status';
    yield serializers.serialize(
      object.thumbStatus,
      specifiedType: const FullType(MediaThumbStatusEnum),
    );
    yield r'thumb_key';
    yield object.thumbKey == null ? null : serializers.serialize(
      object.thumbKey,
      specifiedType: const FullType.nullable(String),
    );
    yield r'rotation';
    yield serializers.serialize(
      object.rotation,
      specifiedType: const FullType(MediaRotationEnum),
    );
    if (object.liveVideo != null) {
      yield r'live_video';
      yield serializers.serialize(
        object.liveVideo,
        specifiedType: const FullType.nullable(String),
      );
    }
    if (object.codec != null) {
      yield r'codec';
      yield serializers.serialize(
        object.codec,
        specifiedType: const FullType.nullable(String),
      );
    }
    if (object.thumbFromPreview != null) {
      yield r'thumb_from_preview';
      yield serializers.serialize(
        object.thumbFromPreview,
        specifiedType: const FullType(bool),
      );
    }
  }

  @override
  Object serialize(
    Serializers serializers,
    Media object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  @override
  Media deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return serializers.deserialize(serialized, specifiedType: FullType($Media)) as $Media;
  }
}

/// a concrete implementation of [Media], since [Media] is not instantiable
@BuiltValue(instantiable: true)
abstract class $Media implements Media, Built<$Media, $MediaBuilder> {
  $Media._();

  factory $Media([void Function($MediaBuilder)? updates]) = _$$Media;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults($MediaBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<$Media> get serializer => _$$MediaSerializer();
}

class _$$MediaSerializer implements PrimitiveSerializer<$Media> {
  @override
  final Iterable<Type> types = const [$Media, _$$Media];

  @override
  final String wireName = r'$Media';

  @override
  Object serialize(
    Serializers serializers,
    $Media object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return serializers.serialize(object, specifiedType: FullType(Media))!;
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required MediaBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'kind':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(MediaKindEnum),
          ) as MediaKindEnum;
          result.kind = valueDes;
          break;
        case r'mime':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.mime = valueDes;
          break;
        case r'taken_at':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(DateTime),
          ) as DateTime?;
          if (valueDes == null) continue;
          result.takenAt = valueDes;
          break;
        case r'taken_source':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(MediaTakenSourceEnum),
          ) as MediaTakenSourceEnum?;
          if (valueDes == null) continue;
          result.takenSource = valueDes;
          break;
        case r'width':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(int),
          ) as int?;
          if (valueDes == null) continue;
          result.width = valueDes;
          break;
        case r'height':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(int),
          ) as int?;
          if (valueDes == null) continue;
          result.height = valueDes;
          break;
        case r'duration_ms':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(int),
          ) as int?;
          if (valueDes == null) continue;
          result.durationMs = valueDes;
          break;
        case r'has_thumb':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.hasThumb = valueDes;
          break;
        case r'thumb_status':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(MediaThumbStatusEnum),
          ) as MediaThumbStatusEnum;
          result.thumbStatus = valueDes;
          break;
        case r'thumb_key':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.thumbKey = valueDes;
          break;
        case r'rotation':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(MediaRotationEnum),
          ) as MediaRotationEnum;
          result.rotation = valueDes;
          break;
        case r'live_video':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.liveVideo = valueDes;
          break;
        case r'codec':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.codec = valueDes;
          break;
        case r'thumb_from_preview':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.thumbFromPreview = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  $Media deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = $MediaBuilder();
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

class MediaKindEnum extends EnumClass {

  @BuiltValueEnumConst(wireName: r'image')
  static const MediaKindEnum image = _$mediaKindEnum_image;
  @BuiltValueEnumConst(wireName: r'video')
  static const MediaKindEnum video = _$mediaKindEnum_video;

  static Serializer<MediaKindEnum> get serializer => _$mediaKindEnumSerializer;

  const MediaKindEnum._(String name): super(name);

  static BuiltSet<MediaKindEnum> get values => _$mediaKindEnumValues;
  static MediaKindEnum valueOf(String name) => _$mediaKindEnumValueOf(name);
}

class MediaTakenSourceEnum extends EnumClass {

  /// Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
  @BuiltValueEnumConst(wireName: r'exif')
  static const MediaTakenSourceEnum exif = _$mediaTakenSourceEnum_exif;
  /// Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
  @BuiltValueEnumConst(wireName: r'sidecar')
  static const MediaTakenSourceEnum sidecar = _$mediaTakenSourceEnum_sidecar;
  /// Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
  @BuiltValueEnumConst(wireName: r'file')
  static const MediaTakenSourceEnum file = _$mediaTakenSourceEnum_file;
  /// Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
  @BuiltValueEnumConst(wireName: r'upload')
  static const MediaTakenSourceEnum upload = _$mediaTakenSourceEnum_upload;

  static Serializer<MediaTakenSourceEnum> get serializer => _$mediaTakenSourceEnumSerializer;

  const MediaTakenSourceEnum._(String name): super(name);

  static BuiltSet<MediaTakenSourceEnum> get values => _$mediaTakenSourceEnumValues;
  static MediaTakenSourceEnum valueOf(String name) => _$mediaTakenSourceEnumValueOf(name);
}

class MediaThumbStatusEnum extends EnumClass {

  /// `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
  @BuiltValueEnumConst(wireName: r'pending')
  static const MediaThumbStatusEnum pending = _$mediaThumbStatusEnum_pending;
  /// `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
  @BuiltValueEnumConst(wireName: r'done')
  static const MediaThumbStatusEnum done = _$mediaThumbStatusEnum_done;
  /// `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
  @BuiltValueEnumConst(wireName: r'failed')
  static const MediaThumbStatusEnum failed = _$mediaThumbStatusEnum_failed;
  /// `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
  @BuiltValueEnumConst(wireName: r'unsupported')
  static const MediaThumbStatusEnum unsupported = _$mediaThumbStatusEnum_unsupported;

  static Serializer<MediaThumbStatusEnum> get serializer => _$mediaThumbStatusEnumSerializer;

  const MediaThumbStatusEnum._(String name): super(name);

  static BuiltSet<MediaThumbStatusEnum> get values => _$mediaThumbStatusEnumValues;
  static MediaThumbStatusEnum valueOf(String name) => _$mediaThumbStatusEnumValueOf(name);
}

class MediaRotationEnum extends EnumClass {

  /// The user's rotation in degrees clockwise (see `setRotation`).
  @BuiltValueEnumConst(wireNumber: 0)
  static const MediaRotationEnum number0 = _$mediaRotationEnum_number0;
  /// The user's rotation in degrees clockwise (see `setRotation`).
  @BuiltValueEnumConst(wireNumber: 90)
  static const MediaRotationEnum number90 = _$mediaRotationEnum_number90;
  /// The user's rotation in degrees clockwise (see `setRotation`).
  @BuiltValueEnumConst(wireNumber: 180)
  static const MediaRotationEnum number180 = _$mediaRotationEnum_number180;
  /// The user's rotation in degrees clockwise (see `setRotation`).
  @BuiltValueEnumConst(wireNumber: 270)
  static const MediaRotationEnum number270 = _$mediaRotationEnum_number270;

  static Serializer<MediaRotationEnum> get serializer => _$mediaRotationEnumSerializer;

  const MediaRotationEnum._(String name): super(name);

  static BuiltSet<MediaRotationEnum> get values => _$mediaRotationEnumValues;
  static MediaRotationEnum valueOf(String name) => _$mediaRotationEnumValueOf(name);
}

