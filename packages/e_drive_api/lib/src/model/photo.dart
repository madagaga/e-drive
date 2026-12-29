//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_collection/built_collection.dart';
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'photo.g.dart';

/// Photo
///
/// Properties:
/// * [spaceId] 
/// * [id] - Node id of the file (use it with `getThumbnail`, `addFavorite`).
/// * [name] 
/// * [path] - Path of the file in its space (for `downloadFile` and `trashNode`).
/// * [kind] 
/// * [mime] 
/// * [takenAt] - Capture time (UTC).
/// * [takenSource] 
/// * [width] 
/// * [height] 
/// * [durationMs] 
/// * [hasThumb] 
/// * [thumbKey] 
/// * [thumbStatus] 
/// * [favorite] 
/// * [rotation] 
/// * [liveVideo] - See `Media.live_video`.
/// * [codec] - See `Media.codec`.
/// * [thumbFromPreview] 
@BuiltValue()
abstract class Photo implements Built<Photo, PhotoBuilder> {
  @BuiltValueField(wireName: r'space_id')
  String get spaceId;

  /// Node id of the file (use it with `getThumbnail`, `addFavorite`).
  @BuiltValueField(wireName: r'id')
  String get id;

  @BuiltValueField(wireName: r'name')
  String get name;

  /// Path of the file in its space (for `downloadFile` and `trashNode`).
  @BuiltValueField(wireName: r'path')
  String get path;

  @BuiltValueField(wireName: r'kind')
  PhotoKindEnum get kind;
  // enum kindEnum {  image,  video,  };

  @BuiltValueField(wireName: r'mime')
  String get mime;

  /// Capture time (UTC).
  @BuiltValueField(wireName: r'taken_at')
  DateTime get takenAt;

  @BuiltValueField(wireName: r'taken_source')
  PhotoTakenSourceEnum? get takenSource;
  // enum takenSourceEnum {  exif,  sidecar,  file,  upload,  ,  };

  @BuiltValueField(wireName: r'width')
  int? get width;

  @BuiltValueField(wireName: r'height')
  int? get height;

  @BuiltValueField(wireName: r'duration_ms')
  int? get durationMs;

  @BuiltValueField(wireName: r'has_thumb')
  bool get hasThumb;

  @BuiltValueField(wireName: r'thumb_key')
  String? get thumbKey;

  @BuiltValueField(wireName: r'thumb_status')
  PhotoThumbStatusEnum get thumbStatus;
  // enum thumbStatusEnum {  pending,  done,  failed,  unsupported,  };

  @BuiltValueField(wireName: r'favorite')
  bool get favorite;

  @BuiltValueField(wireName: r'rotation')
  PhotoRotationEnum get rotation;
  // enum rotationEnum {  0,  90,  180,  270,  };

  /// See `Media.live_video`.
  @BuiltValueField(wireName: r'live_video')
  String? get liveVideo;

  /// See `Media.codec`.
  @BuiltValueField(wireName: r'codec')
  String? get codec;

  @BuiltValueField(wireName: r'thumb_from_preview')
  bool? get thumbFromPreview;

  Photo._();

  factory Photo([void updates(PhotoBuilder b)]) = _$Photo;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(PhotoBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<Photo> get serializer => _$PhotoSerializer();
}

class _$PhotoSerializer implements PrimitiveSerializer<Photo> {
  @override
  final Iterable<Type> types = const [Photo, _$Photo];

  @override
  final String wireName = r'Photo';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    Photo object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'space_id';
    yield serializers.serialize(
      object.spaceId,
      specifiedType: const FullType(String),
    );
    yield r'id';
    yield serializers.serialize(
      object.id,
      specifiedType: const FullType(String),
    );
    yield r'name';
    yield serializers.serialize(
      object.name,
      specifiedType: const FullType(String),
    );
    yield r'path';
    yield serializers.serialize(
      object.path,
      specifiedType: const FullType(String),
    );
    yield r'kind';
    yield serializers.serialize(
      object.kind,
      specifiedType: const FullType(PhotoKindEnum),
    );
    yield r'mime';
    yield serializers.serialize(
      object.mime,
      specifiedType: const FullType(String),
    );
    yield r'taken_at';
    yield serializers.serialize(
      object.takenAt,
      specifiedType: const FullType(DateTime),
    );
    yield r'taken_source';
    yield object.takenSource == null ? null : serializers.serialize(
      object.takenSource,
      specifiedType: const FullType.nullable(PhotoTakenSourceEnum),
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
    yield r'thumb_key';
    yield object.thumbKey == null ? null : serializers.serialize(
      object.thumbKey,
      specifiedType: const FullType.nullable(String),
    );
    yield r'thumb_status';
    yield serializers.serialize(
      object.thumbStatus,
      specifiedType: const FullType(PhotoThumbStatusEnum),
    );
    yield r'favorite';
    yield serializers.serialize(
      object.favorite,
      specifiedType: const FullType(bool),
    );
    yield r'rotation';
    yield serializers.serialize(
      object.rotation,
      specifiedType: const FullType(PhotoRotationEnum),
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
    Photo object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required PhotoBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'space_id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.spaceId = valueDes;
          break;
        case r'id':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.id = valueDes;
          break;
        case r'name':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.name = valueDes;
          break;
        case r'path':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.path = valueDes;
          break;
        case r'kind':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(PhotoKindEnum),
          ) as PhotoKindEnum;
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
            specifiedType: const FullType(DateTime),
          ) as DateTime;
          result.takenAt = valueDes;
          break;
        case r'taken_source':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(PhotoTakenSourceEnum),
          ) as PhotoTakenSourceEnum?;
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
        case r'thumb_key':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.thumbKey = valueDes;
          break;
        case r'thumb_status':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(PhotoThumbStatusEnum),
          ) as PhotoThumbStatusEnum;
          result.thumbStatus = valueDes;
          break;
        case r'favorite':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.favorite = valueDes;
          break;
        case r'rotation':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(PhotoRotationEnum),
          ) as PhotoRotationEnum;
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
  Photo deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = PhotoBuilder();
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

class PhotoKindEnum extends EnumClass {

  @BuiltValueEnumConst(wireName: r'image')
  static const PhotoKindEnum image = _$photoKindEnum_image;
  @BuiltValueEnumConst(wireName: r'video')
  static const PhotoKindEnum video = _$photoKindEnum_video;

  static Serializer<PhotoKindEnum> get serializer => _$photoKindEnumSerializer;

  const PhotoKindEnum._(String name): super(name);

  static BuiltSet<PhotoKindEnum> get values => _$photoKindEnumValues;
  static PhotoKindEnum valueOf(String name) => _$photoKindEnumValueOf(name);
}

class PhotoTakenSourceEnum extends EnumClass {

  @BuiltValueEnumConst(wireName: r'exif')
  static const PhotoTakenSourceEnum exif = _$photoTakenSourceEnum_exif;
  @BuiltValueEnumConst(wireName: r'sidecar')
  static const PhotoTakenSourceEnum sidecar = _$photoTakenSourceEnum_sidecar;
  @BuiltValueEnumConst(wireName: r'file')
  static const PhotoTakenSourceEnum file = _$photoTakenSourceEnum_file;
  @BuiltValueEnumConst(wireName: r'upload')
  static const PhotoTakenSourceEnum upload = _$photoTakenSourceEnum_upload;

  static Serializer<PhotoTakenSourceEnum> get serializer => _$photoTakenSourceEnumSerializer;

  const PhotoTakenSourceEnum._(String name): super(name);

  static BuiltSet<PhotoTakenSourceEnum> get values => _$photoTakenSourceEnumValues;
  static PhotoTakenSourceEnum valueOf(String name) => _$photoTakenSourceEnumValueOf(name);
}

class PhotoThumbStatusEnum extends EnumClass {

  @BuiltValueEnumConst(wireName: r'pending')
  static const PhotoThumbStatusEnum pending = _$photoThumbStatusEnum_pending;
  @BuiltValueEnumConst(wireName: r'done')
  static const PhotoThumbStatusEnum done = _$photoThumbStatusEnum_done;
  @BuiltValueEnumConst(wireName: r'failed')
  static const PhotoThumbStatusEnum failed = _$photoThumbStatusEnum_failed;
  @BuiltValueEnumConst(wireName: r'unsupported')
  static const PhotoThumbStatusEnum unsupported = _$photoThumbStatusEnum_unsupported;

  static Serializer<PhotoThumbStatusEnum> get serializer => _$photoThumbStatusEnumSerializer;

  const PhotoThumbStatusEnum._(String name): super(name);

  static BuiltSet<PhotoThumbStatusEnum> get values => _$photoThumbStatusEnumValues;
  static PhotoThumbStatusEnum valueOf(String name) => _$photoThumbStatusEnumValueOf(name);
}

class PhotoRotationEnum extends EnumClass {

  @BuiltValueEnumConst(wireNumber: 0)
  static const PhotoRotationEnum number0 = _$photoRotationEnum_number0;
  @BuiltValueEnumConst(wireNumber: 90)
  static const PhotoRotationEnum number90 = _$photoRotationEnum_number90;
  @BuiltValueEnumConst(wireNumber: 180)
  static const PhotoRotationEnum number180 = _$photoRotationEnum_number180;
  @BuiltValueEnumConst(wireNumber: 270)
  static const PhotoRotationEnum number270 = _$photoRotationEnum_number270;

  static Serializer<PhotoRotationEnum> get serializer => _$photoRotationEnumSerializer;

  const PhotoRotationEnum._(String name): super(name);

  static BuiltSet<PhotoRotationEnum> get values => _$photoRotationEnumValues;
  static PhotoRotationEnum valueOf(String name) => _$photoRotationEnumValueOf(name);
}

