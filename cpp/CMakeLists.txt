cmake_minimum_required(VERSION 3.16)
project(ferogram VERSION 0.6.8 LANGUAGES CXX)

option(FEROGRAM_BUILD_TESTS "Build the offline tests" OFF)
option(FEROGRAM_BUILD_EXAMPLES "Build the examples" OFF)
set(FEROGRAM_LIB_DIR "" CACHE PATH "Directory that holds libferogram_ffi")

find_library(FEROGRAM_FFI ferogram_ffi HINTS "${FEROGRAM_LIB_DIR}" REQUIRED)
find_package(Threads REQUIRED)

# Header-only: link this target and include "ferogram/ferogram.hpp" (and "ferogram/api.hpp", C++20).
add_library(ferogram INTERFACE)
add_library(ferogram::ferogram ALIAS ferogram)
target_include_directories(ferogram INTERFACE "${CMAKE_CURRENT_SOURCE_DIR}/include")
target_compile_features(ferogram INTERFACE cxx_std_17)
target_link_libraries(ferogram INTERFACE "${FEROGRAM_FFI}" Threads::Threads)
if(CMAKE_CXX_COMPILER_ID MATCHES "GNU|Clang")
  # GCC and Clang warn when a designated initializer leaves optional fields out.
  target_compile_options(ferogram INTERFACE -Wno-missing-field-initializers)
endif()

get_filename_component(_ferogram_lib_dir "${FEROGRAM_FFI}" DIRECTORY)

function(ferogram_executable name source)
  add_executable(${name} ${source})
  target_link_libraries(${name} PRIVATE ferogram::ferogram)
  target_compile_features(${name} PRIVATE cxx_std_20)
  set_target_properties(${name} PROPERTIES BUILD_RPATH "${_ferogram_lib_dir}")
endfunction()

if(FEROGRAM_BUILD_TESTS)
  enable_testing()
  ferogram_executable(ferogram_tests tests/test_offline.cpp)
  add_test(NAME offline COMMAND ferogram_tests)
endif()

if(FEROGRAM_BUILD_EXAMPLES)
  ferogram_executable(ferogram_bot examples/bot.cpp)
  ferogram_executable(ferogram_user examples/user.cpp)
endif()
