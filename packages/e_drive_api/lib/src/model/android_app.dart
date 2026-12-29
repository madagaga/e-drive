//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

// ignore_for_file: unused_element
import 'package:built_value/built_value.dart';
import 'package:built_value/serializer.dart';

part 'android_app.g.dart';

/// AndroidApp
///
/// Properties:
/// * [available] - False when this server has no app to offer; the four next fields are then null.
/// * [version] 
/// * [versionCode] - Android version code (major*10000 + minor*100 + patch).
/// * [size] - Size of the APK in bytes.
/// * [sha256] - SHA-256 of the APK, lowercase hexadecimal.
/// * [minApp] - Oldest app version the running server still serves.
@BuiltValue()
abstract class AndroidApp implements Built<AndroidApp, AndroidAppBuilder> {
  /// False when this server has no app to offer; the four next fields are then null.
  @BuiltValueField(wireName: r'available')
  bool get available;

  @BuiltValueField(wireName: r'version')
  String? get version;

  /// Android version code (major*10000 + minor*100 + patch).
  @BuiltValueField(wireName: r'version_code')
  int? get versionCode;

  /// Size of the APK in bytes.
  @BuiltValueField(wireName: r'size')
  int? get size;

  /// SHA-256 of the APK, lowercase hexadecimal.
  @BuiltValueField(wireName: r'sha256')
  String? get sha256;

  /// Oldest app version the running server still serves.
  @BuiltValueField(wireName: r'min_app')
  String get minApp;

  AndroidApp._();

  factory AndroidApp([void updates(AndroidAppBuilder b)]) = _$AndroidApp;

  @BuiltValueHook(initializeBuilder: true)
  static void _defaults(AndroidAppBuilder b) => b;

  @BuiltValueSerializer(custom: true)
  static Serializer<AndroidApp> get serializer => _$AndroidAppSerializer();
}

class _$AndroidAppSerializer implements PrimitiveSerializer<AndroidApp> {
  @override
  final Iterable<Type> types = const [AndroidApp, _$AndroidApp];

  @override
  final String wireName = r'AndroidApp';

  Iterable<Object?> _serializeProperties(
    Serializers serializers,
    AndroidApp object, {
    FullType specifiedType = FullType.unspecified,
  }) sync* {
    yield r'available';
    yield serializers.serialize(
      object.available,
      specifiedType: const FullType(bool),
    );
    yield r'version';
    yield object.version == null ? null : serializers.serialize(
      object.version,
      specifiedType: const FullType.nullable(String),
    );
    yield r'version_code';
    yield object.versionCode == null ? null : serializers.serialize(
      object.versionCode,
      specifiedType: const FullType.nullable(int),
    );
    yield r'size';
    yield object.size == null ? null : serializers.serialize(
      object.size,
      specifiedType: const FullType.nullable(int),
    );
    yield r'sha256';
    yield object.sha256 == null ? null : serializers.serialize(
      object.sha256,
      specifiedType: const FullType.nullable(String),
    );
    yield r'min_app';
    yield serializers.serialize(
      object.minApp,
      specifiedType: const FullType(String),
    );
  }

  @override
  Object serialize(
    Serializers serializers,
    AndroidApp object, {
    FullType specifiedType = FullType.unspecified,
  }) {
    return _serializeProperties(serializers, object, specifiedType: specifiedType).toList();
  }

  void _deserializeProperties(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
    required List<Object?> serializedList,
    required AndroidAppBuilder result,
    required List<Object?> unhandled,
  }) {
    for (var i = 0; i < serializedList.length; i += 2) {
      final key = serializedList[i] as String;
      final value = serializedList[i + 1];
      switch (key) {
        case r'available':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(bool),
          ) as bool;
          result.available = valueDes;
          break;
        case r'version':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.version = valueDes;
          break;
        case r'version_code':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(int),
          ) as int?;
          if (valueDes == null) continue;
          result.versionCode = valueDes;
          break;
        case r'size':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(int),
          ) as int?;
          if (valueDes == null) continue;
          result.size = valueDes;
          break;
        case r'sha256':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType.nullable(String),
          ) as String?;
          if (valueDes == null) continue;
          result.sha256 = valueDes;
          break;
        case r'min_app':
          final valueDes = serializers.deserialize(
            value,
            specifiedType: const FullType(String),
          ) as String;
          result.minApp = valueDes;
          break;
        default:
          unhandled.add(key);
          unhandled.add(value);
          break;
      }
    }
  }

  @override
  AndroidApp deserialize(
    Serializers serializers,
    Object serialized, {
    FullType specifiedType = FullType.unspecified,
  }) {
    final result = AndroidAppBuilder();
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

