// What Studio is made of, each as a library in this one program: an iPhone app can't start other programs.
#import <Foundation/Foundation.h>

NS_ASSUME_NONNULL_BEGIN

/// Studio itself. Its surroundings are given as NAME=value, since Go read them before the app could set any.
void StartStudio(NSArray<NSString *> *surroundings, NSArray<NSString *> *words);
/// PiPrompter and Multicam. home: where Python's own modules are.
void StartPython(NSString *home, NSArray<NSString *> *words);
/// AnySync.
void StartNode(NSArray<NSString *> *words);
/// Who answers sounddevice.py: given one end of a pair of sockets each time.
void AnswerSound(void (^answer)(int));

/// Who answers own_camera.py, in the same way.
void AnswerCamera(void (^answer)(int));

NS_ASSUME_NONNULL_END
